package httpdelivery

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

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

func newTestRouter(readiness domain.ReadinessChecker) http.Handler {
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	return NewRouter(RouterDeps{
		Logger:         logger,
		CORSOrigins:    []string{"http://localhost:5173"},
		HealthHandler:  NewHealthHandler(readiness),
		CatalogHandler: NewCatalogHandler(usecase.NewCatalogUsecase(stubCatalogRepo{}), logger),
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
