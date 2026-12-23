package usecase_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nusawms/wms-backend/internal/domain"
	"github.com/nusawms/wms-backend/internal/infrastructure"
	"github.com/nusawms/wms-backend/internal/repository"
	"github.com/nusawms/wms-backend/internal/usecase"
)

type failingCourierClient struct {
	err error
}

func (c failingCourierClient) CreateShipment(context.Context, domain.OutboundOrderSummary) (string, error) {
	return "", c.err
}

func seedOutboundBatch(
	t *testing.T,
	pool *pgxpool.Pool,
	locationID, productID uuid.UUID,
	batchNo string,
	expiryDate *time.Time,
	status domain.BatchStatus,
	qtyOnHand int,
) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	err := pool.QueryRow(context.Background(), `
		INSERT INTO inventory_batches (location_id, product_id, batch_no, expiry_date, status, qty_on_hand, qty_reserved, version)
		VALUES ($1, $2, $3, $4, $5, $6, 0, 1)
		RETURNING id
	`, locationID, productID, batchNo, expiryDate, string(status), qtyOnHand).Scan(&id)
	if err != nil {
		t.Fatalf("seed batch %s: %v", batchNo, err)
	}
	return id
}

func TestOutboundEngineIntegration(t *testing.T) {
	pool := setupTestPostgres(t)
	txMgr := repository.NewPostgresTxManager(pool)
	outboundRepo := repository.NewPostgresOutboundRepository(pool)
	courier := infrastructure.NewMockCourierClient()
	uc := usecase.NewOutboundUsecase(txMgr, outboundRepo, courier)

	t.Run("Lifecycle_Allocate_Pick_Dispatch_Outbox_And_CancelGuard", func(t *testing.T) {
		ctx := domain.WithTraceID(context.Background(), "4bf92f3577b34da6a3ce929d0e0e4736")
		locID := seedTestLocation(t, pool, "ZN-O-01", 100)
		prodID := seedTestProduct(t, pool, "SKU-LIFE-01", "8998000000001")
		exp := domain.TodayWIB(time.Now()).AddDate(0, 0, 30)
		batchID := seedOutboundBatch(t, pool, locID, prodID, "LOT-LIFE-1", &exp, domain.BatchStatusAvailable, 20)

		created, err := uc.CreateOrder(ctx, domain.CreateOutboundOrderCommand{
			Items: []domain.CreateOutboundItemInput{{ProductID: prodID, QtyRequested: 6}},
		})
		if err != nil {
			t.Fatalf("CreateOrder: %v", err)
		}
		if created.IdempotentReplay {
			t.Fatalf("expected IdempotentReplay=false")
		}
		if created.Order.Status != domain.OutboundOrderStatusAllocated {
			t.Fatalf("status = %s, want ALLOCATED", created.Order.Status)
		}

		picked, err := uc.PickOrder(ctx, created.Order.ID)
		if err != nil {
			t.Fatalf("PickOrder: %v", err)
		}
		if picked.Status != domain.OutboundOrderStatusPicked || picked.TotalPicked != 6 {
			t.Fatalf("picked = (%s, %d), want (PICKED, 6)", picked.Status, picked.TotalPicked)
		}

		dispatched, err := uc.DispatchOrder(ctx, created.Order.ID)
		if err != nil {
			t.Fatalf("DispatchOrder: %v", err)
		}
		if dispatched.Status != domain.OutboundOrderStatusDispatched {
			t.Fatalf("status = %s, want DISPATCHED", dispatched.Status)
		}
		if dispatched.TrackingNumber == nil || *dispatched.TrackingNumber == "" {
			t.Fatalf("expected non-empty tracking_number")
		}

		var qtyOnHand, qtyReserved, version int
		if err := pool.QueryRow(ctx, `SELECT qty_on_hand, qty_reserved, version FROM inventory_batches WHERE id = $1`, batchID).Scan(&qtyOnHand, &qtyReserved, &version); err != nil {
			t.Fatalf("query batch after dispatch: %v", err)
		}
		if qtyOnHand != 14 || qtyReserved != 0 || version != 2 {
			t.Fatalf("batch after dispatch = (on_hand=%d, reserved=%d, version=%d), want (14, 0, 2)", qtyOnHand, qtyReserved, version)
		}

		var outboxCount int
		var eventType string
		if err := pool.QueryRow(ctx, `SELECT COUNT(*), MAX(event_type) FROM outbox_events WHERE aggregate_id = $1`, created.Order.ID).Scan(&outboxCount, &eventType); err != nil {
			t.Fatalf("query outbox: %v", err)
		}
		if outboxCount != 1 || eventType != string(domain.OutboxEventTypeOutboundDispatched) {
			t.Fatalf("outbox = (count=%d, type=%s), want (1, outbound.dispatched)", outboxCount, eventType)
		}

		if _, err := uc.CancelOrder(ctx, created.Order.ID); err == nil {
			t.Fatalf("expected 409 INVALID_STATE_TRANSITION when cancelling DISPATCHED order")
		} else if appErr, ok := domain.AsAppError(err); !ok || appErr.Code != domain.ErrCodeInvalidStateTransition {
			t.Fatalf("cancel dispatched err = %v, want INVALID_STATE_TRANSITION", err)
		}

		// Cancel on ALLOCATED releases qty_reserved cleanly
		allocated2, err := uc.CreateOrder(ctx, domain.CreateOutboundOrderCommand{
			Items: []domain.CreateOutboundItemInput{{ProductID: prodID, QtyRequested: 4}},
		})
		if err != nil {
			t.Fatalf("CreateOrder 2: %v", err)
		}
		cancelled, err := uc.CancelOrder(ctx, allocated2.Order.ID)
		if err != nil {
			t.Fatalf("CancelOrder: %v", err)
		}
		if cancelled.Status != domain.OutboundOrderStatusCancelled {
			t.Fatalf("status = %s, want CANCELLED", cancelled.Status)
		}
		if err := pool.QueryRow(ctx, `SELECT qty_on_hand, qty_reserved FROM inventory_batches WHERE id = $1`, batchID).Scan(&qtyOnHand, &qtyReserved); err != nil {
			t.Fatalf("query batch after cancel: %v", err)
		}
		if qtyOnHand != 14 || qtyReserved != 0 {
			t.Fatalf("batch after cancel = (on_hand=%d, reserved=%d), want (14, 0)", qtyOnHand, qtyReserved)
		}
	})

	t.Run("FEFO_Ordering_And_Expired_Hold_Exclusions", func(t *testing.T) {
		ctx := context.Background()
		locID := seedTestLocation(t, pool, "ZN-O-FEFO", 200)
		prodID := seedTestProduct(t, pool, "SKU-FEFO-01", "8998000000002")

		today := domain.TodayWIB(time.Now())
		expired := today.AddDate(0, 0, -1)
		earliest := today.AddDate(0, 0, 5)
		later := today.AddDate(0, 0, 45)

		seedOutboundBatch(t, pool, locID, prodID, "LOT-EXPIRED", &expired, domain.BatchStatusAvailable, 50)
		seedOutboundBatch(t, pool, locID, prodID, "LOT-HOLD", &earliest, domain.BatchStatusHold, 50)
		bEarly := seedOutboundBatch(t, pool, locID, prodID, "LOT-EARLY", &earliest, domain.BatchStatusAvailable, 4)
		bLate := seedOutboundBatch(t, pool, locID, prodID, "LOT-LATE", &later, domain.BatchStatusAvailable, 4)
		bNull := seedOutboundBatch(t, pool, locID, prodID, "LOT-NULL", nil, domain.BatchStatusAvailable, 4)

		// Requesting 10 must allocate 4 from LOT-EARLY, 4 from LOT-LATE, 2 from LOT-NULL
		res, err := uc.CreateOrder(ctx, domain.CreateOutboundOrderCommand{
			Items: []domain.CreateOutboundItemInput{{ProductID: prodID, QtyRequested: 10}},
		})
		if err != nil {
			t.Fatalf("CreateOrder FEFO: %v", err)
		}
		allocs := res.Order.Items[0].Allocations
		if len(allocs) != 3 {
			t.Fatalf("allocations len = %d, want 3", len(allocs))
		}
		qtyByBatch := map[uuid.UUID]int{}
		for _, a := range allocs {
			qtyByBatch[a.BatchID] = a.QtyAllocated
		}
		if qtyByBatch[bEarly] != 4 || qtyByBatch[bLate] != 4 || qtyByBatch[bNull] != 2 {
			t.Fatalf("unexpected FEFO allocation split: %+v", qtyByBatch)
		}

		// Only 2 left (in LOT-NULL); requesting 5 must fail with 409 INSUFFICIENT_STOCK
		_, err = uc.CreateOrder(ctx, domain.CreateOutboundOrderCommand{
			Items: []domain.CreateOutboundItemInput{{ProductID: prodID, QtyRequested: 5}},
		})
		if err == nil {
			t.Fatalf("expected 409 INSUFFICIENT_STOCK")
		}
		appErr, ok := domain.AsAppError(err)
		if !ok || appErr.Code != domain.ErrCodeInsufficientStock {
			t.Fatalf("err = %v, want INSUFFICIENT_STOCK", err)
		}
		if appErr.Details["available"] != 2 || appErr.Details["requested"] != 5 {
			t.Fatalf("insufficient stock details = %+v", appErr.Details)
		}
	})

	t.Run("50vs5_AntiOversell_And_ZeroDeadlock", func(t *testing.T) {
		ctx := context.Background()
		locID := seedTestLocation(t, pool, "ZN-O-BATTLE", 50)
		prodID := seedTestProduct(t, pool, "SKU-BATTLE-TEST", "8998000000003")
		exp := domain.TodayWIB(time.Now()).AddDate(0, 0, 30)
		batchID := seedOutboundBatch(t, pool, locID, prodID, "LOT-BATTLE", &exp, domain.BatchStatusAvailable, 5)

		const workers = 50
		startCh := make(chan struct{})
		var wg sync.WaitGroup
		var mu sync.Mutex
		succeeded := 0
		insufficient := 0
		unexpected := []error{}

		for i := 0; i < workers; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-startCh
				_, err := uc.CreateOrder(ctx, domain.CreateOutboundOrderCommand{
					Items: []domain.CreateOutboundItemInput{{ProductID: prodID, QtyRequested: 1}},
				})
				mu.Lock()
				defer mu.Unlock()
				if err == nil {
					succeeded++
					return
				}
				if appErr, ok := domain.AsAppError(err); ok && appErr.Code == domain.ErrCodeInsufficientStock {
					insufficient++
					return
				}
				unexpected = append(unexpected, err)
			}()
		}

		close(startCh)
		wg.Wait()

		if len(unexpected) > 0 {
			t.Fatalf("unexpected errors in 50-vs-5: %v", unexpected)
		}
		if succeeded != 5 || insufficient != 45 {
			t.Fatalf("50-vs-5 counts: succeeded=%d, insufficient=%d, want 5/45", succeeded, insufficient)
		}

		var qtyOnHand, qtyReserved int
		if err := pool.QueryRow(ctx, `SELECT qty_on_hand, qty_reserved FROM inventory_batches WHERE id = $1`, batchID).Scan(&qtyOnHand, &qtyReserved); err != nil {
			t.Fatalf("query battle batch: %v", err)
		}
		if qtyOnHand != 5 || qtyReserved != 5 {
			t.Fatalf("battle batch = (on_hand=%d, reserved=%d), want (5, 5)", qtyOnHand, qtyReserved)
		}
	})

	t.Run("MultiSKU_AntiDeadlock_20Goroutines", func(t *testing.T) {
		ctx := context.Background()
		locID := seedTestLocation(t, pool, "ZN-O-DLOCK", 500)
		prodA := seedTestProduct(t, pool, "SKU-DL-A", "8998000000004")
		prodB := seedTestProduct(t, pool, "SKU-DL-B", "8998000000005")
		exp := domain.TodayWIB(time.Now()).AddDate(0, 0, 30)
		seedOutboundBatch(t, pool, locID, prodA, "LOT-A", &exp, domain.BatchStatusAvailable, 100)
		seedOutboundBatch(t, pool, locID, prodB, "LOT-B", &exp, domain.BatchStatusAvailable, 100)

		const workers = 20
		startCh := make(chan struct{})
		var wg sync.WaitGroup
		var mu sync.Mutex
		errs := []error{}

		for i := 0; i < workers; i++ {
			wg.Add(1)
			go func(idx int) {
				defer wg.Done()
				<-startCh
				items := []domain.CreateOutboundItemInput{
					{ProductID: prodA, QtyRequested: 1},
					{ProductID: prodB, QtyRequested: 1},
				}
				if idx%2 == 1 {
					items = []domain.CreateOutboundItemInput{
						{ProductID: prodB, QtyRequested: 1},
						{ProductID: prodA, QtyRequested: 1},
					}
				}
				_, err := uc.CreateOrder(ctx, domain.CreateOutboundOrderCommand{Items: items})
				if err != nil {
					mu.Lock()
					errs = append(errs, err)
					mu.Unlock()
				}
			}(i)
		}

		close(startCh)
		wg.Wait()

		if len(errs) > 0 {
			t.Fatalf("multi-SKU concurrent orders failed (deadlock?): %v", errs)
		}
	})

	t.Run("IdempotencyKey_ConcurrentRace_10Goroutines", func(t *testing.T) {
		ctx := context.Background()
		locID := seedTestLocation(t, pool, "ZN-O-IDEM", 100)
		prodID := seedTestProduct(t, pool, "SKU-IDEM-01", "8998000000006")
		exp := domain.TodayWIB(time.Now()).AddDate(0, 0, 30)
		seedOutboundBatch(t, pool, locID, prodID, "LOT-IDEM", &exp, domain.BatchStatusAvailable, 50)

		key := fmt.Sprintf("idem-race-%s", uuid.NewString())
		const workers = 10
		startCh := make(chan struct{})
		var wg sync.WaitGroup
		var mu sync.Mutex
		orderIDs := make([]uuid.UUID, 0, workers)
		errs := []error{}

		for i := 0; i < workers; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-startCh
				res, err := uc.CreateOrder(ctx, domain.CreateOutboundOrderCommand{
					IdempotencyKey: &key,
					Items:          []domain.CreateOutboundItemInput{{ProductID: prodID, QtyRequested: 3}},
				})
				mu.Lock()
				defer mu.Unlock()
				if err != nil {
					errs = append(errs, err)
					return
				}
				orderIDs = append(orderIDs, res.Order.ID)
			}()
		}

		close(startCh)
		wg.Wait()

		if len(errs) > 0 {
			t.Fatalf("idempotency race errors: %v", errs)
		}
		if len(orderIDs) != workers {
			t.Fatalf("orderIDs len = %d, want %d", len(orderIDs), workers)
		}
		for _, id := range orderIDs {
			if id != orderIDs[0] {
				t.Fatalf("expected all goroutines to return same order ID %s, got %s", orderIDs[0], id)
			}
		}

		var count int
		if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM outbound_orders WHERE idempotency_key = $1`, key).Scan(&count); err != nil {
			t.Fatalf("count idempotent orders: %v", err)
		}
		if count != 1 {
			t.Fatalf("db order count = %d, want 1", count)
		}
	})

	t.Run("Dispatch_CourierFailure_RollsBackNothing_Returns503", func(t *testing.T) {
		ctx := context.Background()
		locID := seedTestLocation(t, pool, "ZN-O-COURIER", 50)
		prodID := seedTestProduct(t, pool, "SKU-COURIER-01", "8998000000007")
		exp := domain.TodayWIB(time.Now()).AddDate(0, 0, 30)
		seedOutboundBatch(t, pool, locID, prodID, "LOT-COUR", &exp, domain.BatchStatusAvailable, 10)

		created, err := uc.CreateOrder(ctx, domain.CreateOutboundOrderCommand{
			Items: []domain.CreateOutboundItemInput{{ProductID: prodID, QtyRequested: 2}},
		})
		if err != nil {
			t.Fatalf("CreateOrder: %v", err)
		}
		if _, err := uc.PickOrder(ctx, created.Order.ID); err != nil {
			t.Fatalf("PickOrder: %v", err)
		}

		failUC := usecase.NewOutboundUsecase(txMgr, outboundRepo, failingCourierClient{err: errors.New("courier down")})
		if _, err := failUC.DispatchOrder(ctx, created.Order.ID); err == nil {
			t.Fatalf("expected 503 COURIER_UNAVAILABLE")
		} else if appErr, ok := domain.AsAppError(err); !ok || appErr.Code != domain.ErrCodeCourierUnavailable {
			t.Fatalf("err = %v, want COURIER_UNAVAILABLE", err)
		}

		detail, err := uc.GetOrder(ctx, created.Order.ID)
		if err != nil {
			t.Fatalf("GetOrder: %v", err)
		}
		if detail.Status != domain.OutboundOrderStatusPicked {
			t.Fatalf("status = %s, want PICKED after courier failure", detail.Status)
		}
	})
}
