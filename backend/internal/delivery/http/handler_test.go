package httpdelivery

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/nusawms/wms-backend/internal/domain"
	"github.com/nusawms/wms-backend/internal/usecase"
)

type stubReadiness struct {
	pgErr  error
	rmqErr error
}

func (s stubReadiness) CheckPostgres(context.Context) error { return s.pgErr }
func (s stubReadiness) CheckRabbitMQ(context.Context) error { return s.rmqErr }

type stubCatalogRepo struct{}

func (stubCatalogRepo) ListLocations(context.Context, domain.LocationFilter) ([]domain.LocationRackSummary, error) {
	return []domain.LocationRackSummary{}, nil
}
func (stubCatalogRepo) GetLocationByID(_ context.Context, id uuid.UUID) (*domain.LocationRackSummary, error) {
	return nil, domain.NewNotFoundError("location", id.String())
}
func (stubCatalogRepo) ListBatchesByLocationID(context.Context, uuid.UUID) ([]domain.BatchDetail, error) {
	return []domain.BatchDetail{}, nil
}
func (stubCatalogRepo) ListProducts(context.Context, domain.ProductFilter) ([]domain.ProductSummary, int64, error) {
	return []domain.ProductSummary{}, 0, nil
}
func (stubCatalogRepo) GetInventorySummary(context.Context) (*domain.InventorySummary, error) {
	return &domain.InventorySummary{}, nil
}
func (stubCatalogRepo) ListLedger(context.Context, domain.LedgerFilter) ([]domain.StockLedgerEntry, int64, error) {
	return []domain.StockLedgerEntry{}, 0, nil
}

type stubTxManager struct{}

func (stubTxManager) WithinTransaction(ctx context.Context, fn func(ctx context.Context) error) error {
	return fn(ctx)
}

type stubInventoryRepo struct{}

func (stubInventoryRepo) LockLocationByID(_ context.Context, id uuid.UUID) (*domain.LocationCapacity, error) {
	return nil, domain.NewNotFoundError("location", id.String())
}
func (stubInventoryRepo) GetProductBasicByID(_ context.Context, id uuid.UUID) (*domain.ProductBasic, error) {
	return nil, domain.NewNotFoundError("product", id.String())
}
func (stubInventoryRepo) GetLocationOccupancy(context.Context, uuid.UUID) (int, error) {
	return 0, nil
}
func (stubInventoryRepo) GetBatchByNaturalKeyForUpdate(context.Context, uuid.UUID, uuid.UUID, string, domain.BatchStatus) (*domain.BatchDetail, error) {
	return nil, nil
}
func (stubInventoryRepo) InsertInventoryBatch(context.Context, uuid.UUID, uuid.UUID, string, *time.Time, domain.BatchStatus, int) (*domain.BatchDetail, error) {
	return &domain.BatchDetail{}, nil
}
func (stubInventoryRepo) IncrementBatchQtyOnHand(context.Context, uuid.UUID, int) (*domain.BatchDetail, error) {
	return &domain.BatchDetail{}, nil
}
func (stubInventoryRepo) GetBatchDetailByID(_ context.Context, id uuid.UUID) (*domain.BatchDetail, error) {
	return nil, domain.NewNotFoundError("batch", id.String())
}
func (stubInventoryRepo) GetBatchDetailByIDForUpdate(_ context.Context, id uuid.UUID) (*domain.BatchDetail, error) {
	return nil, domain.NewNotFoundError("batch", id.String())
}
func (stubInventoryRepo) UpdateBatchQtyOptimistic(context.Context, uuid.UUID, int, int) (*domain.BatchDetail, bool, error) {
	return nil, false, nil
}
func (stubInventoryRepo) ExistsSiblingBatch(context.Context, uuid.UUID, uuid.UUID, string, domain.BatchStatus, uuid.UUID) (bool, error) {
	return false, nil
}
func (stubInventoryRepo) UpdateBatchStatus(context.Context, uuid.UUID, domain.BatchStatus, domain.BatchStatus) (*domain.BatchDetail, error) {
	return &domain.BatchDetail{}, nil
}
func (stubInventoryRepo) InsertStockLedger(context.Context, domain.CreateLedgerEntryParams) error {
	return nil
}

func newTestRouter(readiness domain.ReadinessChecker) http.Handler {
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	return NewRouter(RouterDeps{
		Logger:           logger,
		CORSOrigins:      []string{"http://localhost:5173"},
		HealthHandler:    NewHealthHandler(readiness),
		CatalogHandler:   NewCatalogHandler(usecase.NewCatalogUsecase(stubCatalogRepo{}), logger),
		InventoryHandler: NewInventoryHandler(usecase.NewInventoryUsecase(stubTxManager{}, stubInventoryRepo{}), logger),
	})
}

func TestHealthAndReadyz(t *testing.T) {
	router := newTestRouter(stubReadiness{})

	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("healthz status = %d, want 200", rec.Code)
	}
	if rec.Header().Get("X-Trace-Id") == "" {
		t.Fatalf("expected X-Trace-Id response header")
	}

	req = httptest.NewRequest(http.MethodGet, "/readyz", nil)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("readyz status = %d, want 200", rec.Code)
	}

	unhealthyRouter := newTestRouter(stubReadiness{rmqErr: errors.New("dial failed")})
	req = httptest.NewRequest(http.MethodGet, "/readyz", nil)
	rec = httptest.NewRecorder()
	unhealthyRouter.ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("unhealthy readyz status = %d, want 503", rec.Code)
	}
}

func TestCatalogValidationAndNotFoundEnvelopes(t *testing.T) {
	router := newTestRouter(stubReadiness{})
	const traceID = "4bf92f3577b34da6a3ce929d0e0e4736"

	cases := []struct {
		name       string
		path       string
		wantStatus int
		wantCode   domain.ErrorCode
	}{
		{"invalid_uuid", "/api/v1/locations/not-a-uuid/batches", http.StatusBadRequest, domain.ErrCodeValidationError},
		{"not_found_location", "/api/v1/locations/" + uuid.NewString() + "/batches", http.StatusNotFound, domain.ErrCodeNotFound},
		{"invalid_location_type", "/api/v1/locations?location_type=INVALID", http.StatusBadRequest, domain.ErrCodeValidationError},
		{"invalid_page", "/api/v1/products?page=0", http.StatusBadRequest, domain.ErrCodeValidationError},
		{"invalid_limit", "/api/v1/products?limit=500", http.StatusBadRequest, domain.ErrCodeValidationError},
		{"invalid_movement_type", "/api/v1/ledger?movement_type=BOGUS", http.StatusBadRequest, domain.ErrCodeValidationError},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tc.path, nil)
			req.Header.Set("X-Trace-Id", traceID)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)

			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d (body: %s)", rec.Code, tc.wantStatus, rec.Body.String())
			}

			var env errorEnvelope
			if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
				t.Fatalf("decode error envelope: %v", err)
			}
			if env.Success {
				t.Fatalf("expected success=false")
			}
			if env.Error.Code != tc.wantCode {
				t.Fatalf("error.code = %s, want %s", env.Error.Code, tc.wantCode)
			}
			if env.TraceID != traceID {
				t.Fatalf("trace_id = %s, want %s", env.TraceID, traceID)
			}
		})
	}
}

func TestInventoryMutationValidationEnvelopes(t *testing.T) {
	router := newTestRouter(stubReadiness{})
	const traceID = "4bf92f3577b34da6a3ce929d0e0e4736"
	validUUID := uuid.NewString()

	cases := []struct {
		name       string
		method     string
		path       string
		body       string
		wantStatus int
		wantCode   domain.ErrorCode
	}{
		{
			name:       "receive_invalid_json",
			method:     http.MethodPost,
			path:       "/api/v1/inventory/receive-putaway",
			body:       `{invalid`,
			wantStatus: http.StatusBadRequest,
			wantCode:   domain.ErrCodeValidationError,
		},
		{
			name:       "receive_invalid_qty_and_date",
			method:     http.MethodPost,
			path:       "/api/v1/inventory/receive-putaway",
			body:       `{"location_id":"` + validUUID + `","product_id":"` + validUUID + `","batch_no":"LOT-1","expiry_date":"24-12-2026","qty":0}`,
			wantStatus: http.StatusBadRequest,
			wantCode:   domain.ErrCodeValidationError,
		},
		{
			name:       "receive_unknown_location_404",
			method:     http.MethodPost,
			path:       "/api/v1/inventory/receive-putaway",
			body:       `{"location_id":"` + validUUID + `","product_id":"` + validUUID + `","batch_no":"LOT-1","qty":5}`,
			wantStatus: http.StatusNotFound,
			wantCode:   domain.ErrCodeNotFound,
		},
		{
			name:       "opname_invalid_uuid",
			method:     http.MethodPatch,
			path:       "/api/v1/inventory/batches/bad-uuid/opname",
			body:       `{"qty_on_hand":5,"version":1}`,
			wantStatus: http.StatusBadRequest,
			wantCode:   domain.ErrCodeValidationError,
		},
		{
			name:       "opname_missing_qty_on_hand",
			method:     http.MethodPatch,
			path:       "/api/v1/inventory/batches/" + validUUID + "/opname",
			body:       `{"version":1}`,
			wantStatus: http.StatusBadRequest,
			wantCode:   domain.ErrCodeValidationError,
		},
		{
			name:       "opname_not_found",
			method:     http.MethodPatch,
			path:       "/api/v1/inventory/batches/" + validUUID + "/opname",
			body:       `{"qty_on_hand":0,"version":1}`,
			wantStatus: http.StatusNotFound,
			wantCode:   domain.ErrCodeNotFound,
		},
		{
			name:       "status_invalid_enum",
			method:     http.MethodPatch,
			path:       "/api/v1/inventory/batches/" + validUUID + "/status",
			body:       `{"status":"QUARANTINE"}`,
			wantStatus: http.StatusBadRequest,
			wantCode:   domain.ErrCodeValidationError,
		},
		{
			name:       "status_not_found",
			method:     http.MethodPatch,
			path:       "/api/v1/inventory/batches/" + validUUID + "/status",
			body:       `{"status":"HOLD"}`,
			wantStatus: http.StatusNotFound,
			wantCode:   domain.ErrCodeNotFound,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.path, bytes.NewBufferString(tc.body))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("X-Trace-Id", traceID)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)

			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d (body: %s)", rec.Code, tc.wantStatus, rec.Body.String())
			}

			var env errorEnvelope
			if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
				t.Fatalf("decode error envelope: %v", err)
			}
			if env.Success {
				t.Fatalf("expected success=false")
			}
			if env.Error.Code != tc.wantCode {
				t.Fatalf("error.code = %s, want %s", env.Error.Code, tc.wantCode)
			}
			if env.TraceID != traceID {
				t.Fatalf("trace_id = %s, want %s", env.TraceID, traceID)
			}
		})
	}
}

type stubOutboundRepo struct{}

func (stubOutboundRepo) GetProductBasicByID(_ context.Context, id uuid.UUID) (*domain.ProductBasic, error) {
	return nil, domain.NewNotFoundError("product", id.String())
}
func (stubOutboundRepo) GetOutboundOrderIDByIdempotencyKey(context.Context, string) (uuid.UUID, bool, error) {
	return uuid.Nil, false, nil
}
func (stubOutboundRepo) InsertOutboundOrder(context.Context, string, domain.OutboundOrderStatus, *string) (*domain.OutboundOrderSummary, error) {
	return &domain.OutboundOrderSummary{}, nil
}
func (stubOutboundRepo) LockOutboundOrderForUpdate(_ context.Context, id uuid.UUID) (*domain.OutboundOrderSummary, error) {
	return nil, domain.NewNotFoundError("outbound_order", id.String())
}
func (stubOutboundRepo) UpdateOutboundOrderStatus(context.Context, uuid.UUID, domain.OutboundOrderStatus, *string) error {
	return nil
}
func (stubOutboundRepo) ListOutboundOrders(context.Context, domain.OutboundOrderFilter) ([]domain.OutboundOrderSummary, int64, error) {
	return []domain.OutboundOrderSummary{}, 0, nil
}
func (stubOutboundRepo) GetOutboundOrderDetail(_ context.Context, id uuid.UUID) (*domain.OutboundOrderDetail, error) {
	return nil, domain.NewNotFoundError("outbound_order", id.String())
}
func (stubOutboundRepo) LockFEFOEligibleBatches(context.Context, uuid.UUID) ([]domain.FEFOEligibleBatch, error) {
	return nil, nil
}
func (stubOutboundRepo) InsertOutboundItem(context.Context, uuid.UUID, uuid.UUID, int, int) (uuid.UUID, error) {
	return uuid.Nil, nil
}
func (stubOutboundRepo) InsertOutboundAllocation(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, int, domain.OutboundAllocationStatus) error {
	return nil
}
func (stubOutboundRepo) ReserveBatchStock(context.Context, uuid.UUID, int) (int, error) {
	return 0, nil
}
func (stubOutboundRepo) MarkOrderItemsAndAllocationsPicked(context.Context, uuid.UUID) error {
	return nil
}
func (stubOutboundRepo) ListOrderAllocationsAndLockBatches(context.Context, uuid.UUID) ([]domain.AllocationMutationTarget, error) {
	return nil, nil
}
func (stubOutboundRepo) DispatchBatchStock(context.Context, uuid.UUID, int) (int, error) {
	return 0, nil
}
func (stubOutboundRepo) ReleaseBatchStock(context.Context, uuid.UUID, int) (int, error) {
	return 0, nil
}
func (stubOutboundRepo) UpdateOrderAllocationsStatus(context.Context, uuid.UUID, domain.OutboundAllocationStatus) error {
	return nil
}
func (stubOutboundRepo) InsertOutboxEvent(context.Context, string, uuid.UUID, domain.OutboxEventType, []byte) (uuid.UUID, error) {
	return uuid.Nil, nil
}
func (stubOutboundRepo) InsertStockLedger(context.Context, domain.CreateLedgerEntryParams) error {
	return nil
}

type stubCourierClient struct{}

func (stubCourierClient) CreateShipment(context.Context, domain.OutboundOrderSummary) (string, error) {
	return "NSX-TEST-001", nil
}

func TestOutboundHandlerValidationAndEnvelope(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	outboundUC := usecase.NewOutboundUsecase(stubTxManager{}, stubOutboundRepo{}, stubCourierClient{})
	router := NewRouter(RouterDeps{
		Logger:          logger,
		CORSOrigins:     []string{"http://localhost:5173"},
		HealthHandler:   NewHealthHandler(stubReadiness{}),
		CatalogHandler:  NewCatalogHandler(usecase.NewCatalogUsecase(stubCatalogRepo{}), logger),
		OutboundHandler: NewOutboundHandler(outboundUC, logger),
	})

	const validUUID = "11111111-1111-1111-1111-111111111111"
	const traceID = "99887766554433221100ffeeddccbbaa"

	t.Run("list_orders_ok", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/outbound/orders?status=ALLOCATED&page=1&limit=10", nil)
		req.Header.Set("X-Trace-Id", traceID)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200 (body: %s)", rec.Code, rec.Body.String())
		}
	})

	cases := []struct {
		name       string
		method     string
		path       string
		body       string
		wantStatus int
		wantCode   domain.ErrorCode
	}{
		{
			name:       "create_empty_items",
			method:     http.MethodPost,
			path:       "/api/v1/outbound/orders",
			body:       `{"items":[]}`,
			wantStatus: http.StatusBadRequest,
			wantCode:   domain.ErrCodeValidationError,
		},
		{
			name:       "create_invalid_qty",
			method:     http.MethodPost,
			path:       "/api/v1/outbound/orders",
			body:       `{"items":[{"product_id":"` + validUUID + `","qty_requested":0}]}`,
			wantStatus: http.StatusBadRequest,
			wantCode:   domain.ErrCodeValidationError,
		},
		{
			name:       "list_invalid_status",
			method:     http.MethodGet,
			path:       "/api/v1/outbound/orders?status=UNKNOWN",
			wantStatus: http.StatusBadRequest,
			wantCode:   domain.ErrCodeValidationError,
		},
		{
			name:       "get_invalid_uuid",
			method:     http.MethodGet,
			path:       "/api/v1/outbound/orders/not-a-uuid",
			wantStatus: http.StatusBadRequest,
			wantCode:   domain.ErrCodeValidationError,
		},
		{
			name:       "get_not_found",
			method:     http.MethodGet,
			path:       "/api/v1/outbound/orders/" + validUUID,
			wantStatus: http.StatusNotFound,
			wantCode:   domain.ErrCodeNotFound,
		},
		{
			name:       "pick_not_found",
			method:     http.MethodPost,
			path:       "/api/v1/outbound/orders/" + validUUID + "/pick",
			wantStatus: http.StatusNotFound,
			wantCode:   domain.ErrCodeNotFound,
		},
		{
			name:       "dispatch_not_found",
			method:     http.MethodPost,
			path:       "/api/v1/outbound/orders/" + validUUID + "/dispatch",
			wantStatus: http.StatusNotFound,
			wantCode:   domain.ErrCodeNotFound,
		},
		{
			name:       "cancel_invalid_uuid",
			method:     http.MethodPost,
			path:       "/api/v1/outbound/orders/bad-id/cancel",
			wantStatus: http.StatusBadRequest,
			wantCode:   domain.ErrCodeValidationError,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.path, bytes.NewBufferString(tc.body))
			if tc.body != "" {
				req.Header.Set("Content-Type", "application/json")
			}
			req.Header.Set("X-Trace-Id", traceID)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)

			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d (body: %s)", rec.Code, tc.wantStatus, rec.Body.String())
			}

			var env errorEnvelope
			if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
				t.Fatalf("decode error envelope: %v", err)
			}
			if env.Success {
				t.Fatalf("expected success=false")
			}
			if env.Error.Code != tc.wantCode {
				t.Fatalf("error.code = %s, want %s", env.Error.Code, tc.wantCode)
			}
			if env.TraceID != traceID {
				t.Fatalf("trace_id = %s, want %s", env.TraceID, traceID)
			}
		})
	}
}

type stubEventRepo struct{}

func (stubEventRepo) ClaimPendingOutboxEvents(context.Context, int) ([]domain.OutboxEvent, error) {
	return nil, nil
}
func (stubEventRepo) MarkOutboxEventPublished(context.Context, uuid.UUID) error { return nil }
func (stubEventRepo) RecordOutboxEventFailure(context.Context, uuid.UUID, int) error {
	return nil
}
func (stubEventRepo) InsertOutboxEvent(context.Context, string, uuid.UUID, domain.OutboxEventType, json.RawMessage) (uuid.UUID, error) {
	return uuid.New(), nil
}
func (stubEventRepo) InsertProcessedEvent(context.Context, uuid.UUID, string) (bool, error) {
	return true, nil
}
func (stubEventRepo) InsertDeadLetterEvent(context.Context, uuid.UUID, string, json.RawMessage, string) (domain.DeadLetterEvent, error) {
	return domain.DeadLetterEvent{}, nil
}
func (stubEventRepo) ListDeadLetterEvents(context.Context, domain.DeadLetterFilter) ([]domain.DeadLetterEvent, int64, error) {
	return nil, 0, nil
}
func (stubEventRepo) GetDeadLetterEventForUpdate(_ context.Context, id uuid.UUID) (domain.DeadLetterEvent, error) {
	return domain.DeadLetterEvent{}, domain.NewNotFoundError("dead_letter_event", id.String())
}
func (stubEventRepo) MarkDeadLetterEventReplayed(context.Context, uuid.UUID) (domain.DeadLetterEvent, error) {
	return domain.DeadLetterEvent{}, nil
}

func TestChaosHandlerValidationAndEnvelope(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	eventsUC := usecase.NewEventUsecase(stubTxManager{}, stubEventRepo{}, nil, logger)
	router := NewRouter(RouterDeps{
		Logger:        logger,
		HealthHandler: NewHealthHandler(stubReadiness{}),
		ChaosHandler:  NewChaosHandler(eventsUC, logger),
	})

	validUUID := uuid.NewString()
	traceID := "4bf92f3577b34da6a3ce929d0e0e4736"

	cases := []struct {
		name       string
		method     string
		path       string
		wantStatus int
		wantCode   domain.ErrorCode
	}{
		{
			name:       "list_dlq_invalid_status",
			method:     http.MethodGet,
			path:       "/api/v1/chaos/dlq?status=INVALID",
			wantStatus: http.StatusBadRequest,
			wantCode:   domain.ErrCodeValidationError,
		},
		{
			name:       "list_dlq_invalid_limit",
			method:     http.MethodGet,
			path:       "/api/v1/chaos/dlq?limit=500",
			wantStatus: http.StatusBadRequest,
			wantCode:   domain.ErrCodeValidationError,
		},
		{
			name:       "replay_dlq_invalid_uuid",
			method:     http.MethodPost,
			path:       "/api/v1/chaos/dlq/not-a-uuid/replay",
			wantStatus: http.StatusBadRequest,
			wantCode:   domain.ErrCodeValidationError,
		},
		{
			name:       "replay_dlq_not_found",
			method:     http.MethodPost,
			path:       "/api/v1/chaos/dlq/" + validUUID + "/replay",
			wantStatus: http.StatusNotFound,
			wantCode:   domain.ErrCodeNotFound,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.path, nil)
			req.Header.Set("X-Trace-Id", traceID)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)

			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d (body: %s)", rec.Code, tc.wantStatus, rec.Body.String())
			}

			var env errorEnvelope
			if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
				t.Fatalf("decode error envelope: %v", err)
			}
			if env.Success {
				t.Fatalf("expected success=false")
			}
			if env.Error.Code != tc.wantCode {
				t.Fatalf("error.code = %s, want %s", env.Error.Code, tc.wantCode)
			}
			if env.TraceID != traceID {
				t.Fatalf("trace_id = %s, want %s", env.TraceID, traceID)
			}
		})
	}
}

func TestHostileInputIsRejectedAsBadRequest(t *testing.T) {
	router := newTestRouter(stubReadiness{})
	id := uuid.NewString()
	cases := []struct{ name, method, path, body string }{
		{"page overflow", http.MethodGet, "/api/v1/products?page=9223372036854775807", ""},
		{"nul in search", http.MethodGet, "/api/v1/products?search=a%00b", ""},
		{"broken utf8 in search", http.MethodGet, "/api/v1/products?search=%ff", ""},
		{"nul in notes", http.MethodPatch, "/api/v1/inventory/batches/" + id + "/opname", `{"qty_on_hand":1,"version":1,"notes":"a\u0000b"}`},
		{"huge opname", http.MethodPatch, "/api/v1/inventory/batches/" + id + "/opname", `{"qty_on_hand":3000000000,"version":1}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, httptest.NewRequest(tc.method, tc.path, bytes.NewBufferString(tc.body)))
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, body = %s, want 400", rec.Code, rec.Body.String())
			}
		})
	}
}
