package usecase_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nusawms/wms-backend/internal/domain"
	"github.com/nusawms/wms-backend/internal/repository"
	"github.com/nusawms/wms-backend/internal/usecase"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
)

func setupTestPostgres(t *testing.T) *pgxpool.Pool {
	t.Helper()

	ctx := context.Background()
	container, err := postgres.Run(ctx,
		"postgres:17-alpine",
		postgres.WithDatabase("wms_test"),
		postgres.WithUsername("wms_user"),
		postgres.WithPassword("wms_secret"),
		testcontainers.WithEnv(map[string]string{
			"TZ":   "Asia/Jakarta",
			"PGTZ": "Asia/Jakarta",
		}),
		testcontainers.WithWaitStrategy(
			wait.ForLog("database system is ready to accept connections").
				WithOccurrence(2).
				WithStartupTimeout(45*time.Second),
		),
	)
	if err != nil {
		t.Fatalf("start postgres testcontainer: %v", err)
	}
	t.Cleanup(func() {
		_ = container.Terminate(context.Background())
	})

	connStr, err := container.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		t.Fatalf("postgres connection string: %v", err)
	}

	pool, err := pgxpool.New(ctx, connStr)
	if err != nil {
		t.Fatalf("create pgx pool: %v", err)
	}
	t.Cleanup(pool.Close)

	migrationPath := filepath.Join("..", "..", "migrations", "000001_init_schema.up.sql")
	ddl, err := os.ReadFile(migrationPath)
	if err != nil {
		t.Fatalf("read migration file: %v", err)
	}
	if _, err := pool.Exec(ctx, string(ddl)); err != nil {
		t.Fatalf("apply schema migration: %v", err)
	}

	return pool
}

func seedTestLocation(t *testing.T, pool *pgxpool.Pool, code string, maxCapacity int) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	err := pool.QueryRow(context.Background(), `
		INSERT INTO locations (code, zone, aisle, rack, bin, max_capacity, location_type)
		VALUES ($1, 'ZN-T', 'A01', 'R01', 'B01', $2, 'STORAGE')
		RETURNING id
	`, code, maxCapacity).Scan(&id)
	if err != nil {
		t.Fatalf("seed location %s: %v", code, err)
	}
	return id
}

func seedTestProduct(t *testing.T, pool *pgxpool.Pool, sku, barcode string) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	err := pool.QueryRow(context.Background(), `
		INSERT INTO products (sku, barcode, name, base_unit, min_stock_threshold)
		VALUES ($1, $2, $3, 'PCS', 5)
		RETURNING id
	`, sku, barcode, "Test Product "+sku).Scan(&id)
	if err != nil {
		t.Fatalf("seed product %s: %v", sku, err)
	}
	return id
}

func TestInventoryMutationsIntegration(t *testing.T) {
	pool := setupTestPostgres(t)
	txMgr := repository.NewPostgresTxManager(pool)
	repo := repository.NewPostgresInventoryRepository(pool)
	uc := usecase.NewInventoryUsecase(txMgr, repo)

	t.Run("ReceivePutaway_ConcurrentCapacityLock_20Goroutines", func(t *testing.T) {
		ctx := context.Background()
		locID := seedTestLocation(t, pool, "ZN-T-CAP-01", 25)
		prodID := seedTestProduct(t, pool, "SKU-CAP-01", "8999000000001")
		expiry := domain.TodayWIB(time.Now()).AddDate(0, 0, 30)

		const workers = 20
		const qtyPerWorker = 5

		startCh := make(chan struct{})
		var wg sync.WaitGroup
		var mu sync.Mutex
		succeeded := 0
		capacityRejected := 0
		unexpectedErrs := []error{}

		for i := 0; i < workers; i++ {
			wg.Add(1)
			go func(idx int) {
				defer wg.Done()
				<-startCh
				_, err := uc.ReceivePutaway(ctx, domain.ReceivePutawayCommand{
					LocationID: locID,
					ProductID:  prodID,
					BatchNo:    fmt.Sprintf("LOT-CONC-%02d", idx),
					ExpiryDate: &expiry,
					Qty:        qtyPerWorker,
				})
				mu.Lock()
				defer mu.Unlock()
				if err == nil {
					succeeded++
					return
				}
				if appErr, ok := domain.AsAppError(err); ok && appErr.Code == domain.ErrCodeLocationCapacityExceeded {
					capacityRejected++
					return
				}
				unexpectedErrs = append(unexpectedErrs, err)
			}(i)
		}

		close(startCh)
		wg.Wait()

		if len(unexpectedErrs) > 0 {
			t.Fatalf("unexpected errors: %v", unexpectedErrs)
		}
		if succeeded != 5 || capacityRejected != 15 {
			t.Fatalf("got succeeded=%d, capacityRejected=%d; want 5 and 15", succeeded, capacityRejected)
		}

		var totalOnHand int
		if err := pool.QueryRow(ctx, `SELECT COALESCE(SUM(qty_on_hand), 0)::int FROM inventory_batches WHERE location_id = $1`, locID).Scan(&totalOnHand); err != nil {
			t.Fatalf("query total occupancy: %v", err)
		}
		if totalOnHand != 25 {
			t.Fatalf("total qty_on_hand = %d, want 25 (must never exceed max_capacity)", totalOnHand)
		}

		var ledgerCount int
		if err := pool.QueryRow(ctx, `SELECT COUNT(*)::int FROM stock_ledger WHERE location_id = $1 AND movement_type = 'RECEIVE_PUTAWAY'`, locID).Scan(&ledgerCount); err != nil {
			t.Fatalf("query ledger count: %v", err)
		}
		if ledgerCount != 5 {
			t.Fatalf("stock_ledger RECEIVE_PUTAWAY count = %d, want 5", ledgerCount)
		}
	})

	t.Run("ReceivePutaway_UpsertAndExpiryMismatch", func(t *testing.T) {
		ctx := context.Background()
		locID := seedTestLocation(t, pool, "ZN-T-UPS-01", 50)
		prodID := seedTestProduct(t, pool, "SKU-UPS-01", "8999000000002")
		exp1 := domain.TodayWIB(time.Now()).AddDate(0, 0, 20)
		exp2 := domain.TodayWIB(time.Now()).AddDate(0, 0, 45)

		res1, err := uc.ReceivePutaway(ctx, domain.ReceivePutawayCommand{
			LocationID: locID,
			ProductID:  prodID,
			BatchNo:    "LOT-SAME",
			ExpiryDate: &exp1,
			Qty:        10,
		})
		if err != nil {
			t.Fatalf("first receive failed: %v", err)
		}
		if res1.Batch.QtyOnHand != 10 || res1.Batch.Version != 1 || res1.LocationOccupancy != 10 {
			t.Fatalf("unexpected first receive result: %+v", res1)
		}

		res2, err := uc.ReceivePutaway(ctx, domain.ReceivePutawayCommand{
			LocationID: locID,
			ProductID:  prodID,
			BatchNo:    "LOT-SAME",
			ExpiryDate: &exp1,
			Qty:        7,
		})
		if err != nil {
			t.Fatalf("second receive upsert failed: %v", err)
		}
		if res2.Batch.ID != res1.Batch.ID || res2.Batch.QtyOnHand != 17 || res2.Batch.Version != 2 || res2.LocationOccupancy != 17 {
			t.Fatalf("unexpected upsert result: %+v", res2)
		}

		_, err = uc.ReceivePutaway(ctx, domain.ReceivePutawayCommand{
			LocationID: locID,
			ProductID:  prodID,
			BatchNo:    "LOT-SAME",
			ExpiryDate: &exp2,
			Qty:        3,
		})
		appErr, ok := domain.AsAppError(err)
		if !ok || appErr.Code != domain.ErrCodeValidationError || appErr.HTTPStatus != 400 {
			t.Fatalf("expected 400 VALIDATION_ERROR on expiry mismatch, got: %v", err)
		}

		_, err = uc.ReceivePutaway(ctx, domain.ReceivePutawayCommand{
			LocationID: uuid.New(),
			ProductID:  prodID,
			BatchNo:    "LOT-404",
			Qty:        1,
		})
		appErr, ok = domain.AsAppError(err)
		if !ok || appErr.Code != domain.ErrCodeNotFound || appErr.HTTPStatus != 404 {
			t.Fatalf("expected 404 NOT_FOUND on unknown location, got: %v", err)
		}
	})

	t.Run("Opname_ConcurrentOptimisticLockAndGuards", func(t *testing.T) {
		ctx := context.Background()
		locID := seedTestLocation(t, pool, "ZN-T-OPN-01", 30)
		prodID := seedTestProduct(t, pool, "SKU-OPN-01", "8999000000003")

		var batchID uuid.UUID
		err := pool.QueryRow(ctx, `
			INSERT INTO inventory_batches (location_id, product_id, batch_no, status, qty_on_hand, qty_reserved, version)
			VALUES ($1, $2, 'LOT-OPN-01', 'AVAILABLE', 20, 5, 1)
			RETURNING id
		`, locID, prodID).Scan(&batchID)
		if err != nil {
			t.Fatalf("seed opname batch: %v", err)
		}

		startCh := make(chan struct{})
		targets := []int{18, 22}
		var wg sync.WaitGroup
		var mu sync.Mutex
		succeeded := 0
		conflicts := 0
		unexpectedErrs := []error{}

		for _, targetQty := range targets {
			wg.Add(1)
			go func(q int) {
				defer wg.Done()
				<-startCh
				note := "cycle count check"
				_, opErr := uc.Opname(ctx, domain.OpnameCommand{
					BatchID:   batchID,
					QtyOnHand: q,
					Version:   1,
					Notes:     &note,
				})
				mu.Lock()
				defer mu.Unlock()
				if opErr == nil {
					succeeded++
					return
				}
				if appErr, ok := domain.AsAppError(opErr); ok && appErr.Code == domain.ErrCodeOptimisticLockConflict && appErr.HTTPStatus == 409 {
					conflicts++
					return
				}
				unexpectedErrs = append(unexpectedErrs, opErr)
			}(targetQty)
		}

		close(startCh)
		wg.Wait()

		if len(unexpectedErrs) > 0 {
			t.Fatalf("unexpected opname errors: %v", unexpectedErrs)
		}
		if succeeded != 1 || conflicts != 1 {
			t.Fatalf("got succeeded=%d, conflicts=%d; want 1 and 1", succeeded, conflicts)
		}

		var ledgerCount int
		if err := pool.QueryRow(ctx, `SELECT COUNT(*)::int FROM stock_ledger WHERE batch_id = $1 AND movement_type = 'OPNAME_ADJ'`, batchID).Scan(&ledgerCount); err != nil {
			t.Fatalf("query opname ledger count: %v", err)
		}
		if ledgerCount != 1 {
			t.Fatalf("OPNAME_ADJ ledger count = %d, want 1", ledgerCount)
		}

		// second concurrent round: two upward opnames racing on version=2 -> 1 success, 1 conflict
		startCh2 := make(chan struct{})
		upTargets := []int{24, 26}
		succeeded2 := 0
		conflicts2 := 0
		unexpectedErrs2 := []error{}
		for _, targetQty := range upTargets {
			wg.Add(1)
			go func(q int) {
				defer wg.Done()
				<-startCh2
				_, opErr := uc.Opname(ctx, domain.OpnameCommand{
					BatchID:   batchID,
					QtyOnHand: q,
					Version:   2,
				})
				mu.Lock()
				defer mu.Unlock()
				if opErr == nil {
					succeeded2++
					return
				}
				if appErr, ok := domain.AsAppError(opErr); ok && appErr.Code == domain.ErrCodeOptimisticLockConflict && appErr.HTTPStatus == 409 {
					conflicts2++
					return
				}
				unexpectedErrs2 = append(unexpectedErrs2, opErr)
			}(targetQty)
		}
		close(startCh2)
		wg.Wait()

		if len(unexpectedErrs2) > 0 {
			t.Fatalf("unexpected upward opname errors: %v", unexpectedErrs2)
		}
		if succeeded2 != 1 || conflicts2 != 1 {
			t.Fatalf("upward round got succeeded=%d, conflicts=%d; want 1 and 1", succeeded2, conflicts2)
		}

		// qty_on_hand < qty_reserved (5) -> 422 QTY_BELOW_RESERVED
		_, err = uc.Opname(ctx, domain.OpnameCommand{
			BatchID:   batchID,
			QtyOnHand: 4,
			Version:   3,
		})
		appErr, ok := domain.AsAppError(err)
		if !ok || appErr.Code != domain.ErrCodeQtyBelowReserved || appErr.HTTPStatus != 422 {
			t.Fatalf("expected 422 QTY_BELOW_RESERVED, got: %v", err)
		}

		// upward adjustment exceeding max_capacity (30) -> 409 LOCATION_CAPACITY_EXCEEDED
		_, err = uc.Opname(ctx, domain.OpnameCommand{
			BatchID:   batchID,
			QtyOnHand: 35,
			Version:   3,
		})
		appErr, ok = domain.AsAppError(err)
		if !ok || appErr.Code != domain.ErrCodeLocationCapacityExceeded || appErr.HTTPStatus != 409 {
			t.Fatalf("expected 409 LOCATION_CAPACITY_EXCEEDED, got: %v", err)
		}

		// unknown batch -> 404 NOT_FOUND
		_, err = uc.Opname(ctx, domain.OpnameCommand{
			BatchID:   uuid.New(),
			QtyOnHand: 10,
			Version:   1,
		})
		appErr, ok = domain.AsAppError(err)
		if !ok || appErr.Code != domain.ErrCodeNotFound || appErr.HTTPStatus != 404 {
			t.Fatalf("expected 404 NOT_FOUND, got: %v", err)
		}
	})

	t.Run("StockHoldToggle_HappyAndErrorPaths", func(t *testing.T) {
		ctx := context.Background()
		locID := seedTestLocation(t, pool, "ZN-T-HLD-01", 60)
		prodID := seedTestProduct(t, pool, "SKU-HLD-01", "8999000000004")

		var freeBatchID uuid.UUID
		if err := pool.QueryRow(ctx, `
			INSERT INTO inventory_batches (location_id, product_id, batch_no, status, qty_on_hand, qty_reserved, version)
			VALUES ($1, $2, 'LOT-HLD-FREE', 'AVAILABLE', 15, 0, 1)
			RETURNING id
		`, locID, prodID).Scan(&freeBatchID); err != nil {
			t.Fatalf("seed free batch: %v", err)
		}

		note := "qc sample inspection"
		holdRes, err := uc.UpdateBatchStatus(ctx, domain.UpdateBatchStatusCommand{
			BatchID: freeBatchID,
			Status:  domain.BatchStatusHold,
			Notes:   &note,
		})
		if err != nil {
			t.Fatalf("hold toggle failed: %v", err)
		}
		if holdRes.Batch.Status != domain.BatchStatusHold || holdRes.Batch.Version != 2 || holdRes.Batch.QtyOnHand != 15 {
			t.Fatalf("unexpected hold result: %+v", holdRes.Batch)
		}

		// holding an already HOLD batch -> 409 INVALID_STATE_TRANSITION
		_, err = uc.UpdateBatchStatus(ctx, domain.UpdateBatchStatusCommand{
			BatchID: freeBatchID,
			Status:  domain.BatchStatusHold,
		})
		appErr, ok := domain.AsAppError(err)
		if !ok || appErr.Code != domain.ErrCodeInvalidStateTransition || appErr.HTTPStatus != 409 {
			t.Fatalf("expected 409 INVALID_STATE_TRANSITION on same status, got: %v", err)
		}

		// release back to AVAILABLE
		availRes, err := uc.UpdateBatchStatus(ctx, domain.UpdateBatchStatusCommand{
			BatchID: freeBatchID,
			Status:  domain.BatchStatusAvailable,
		})
		if err != nil {
			t.Fatalf("release hold failed: %v", err)
		}
		if availRes.Batch.Status != domain.BatchStatusAvailable || availRes.Batch.Version != 3 {
			t.Fatalf("unexpected release result: %+v", availRes.Batch)
		}

		var statusLedgerCount int
		if err := pool.QueryRow(ctx, `
			SELECT COUNT(*)::int FROM stock_ledger
			WHERE batch_id = $1 AND movement_type = 'STATUS_CHANGE' AND qty_change = 0
		`, freeBatchID).Scan(&statusLedgerCount); err != nil {
			t.Fatalf("query status_change ledger: %v", err)
		}
		if statusLedgerCount != 2 {
			t.Fatalf("STATUS_CHANGE ledger count = %d, want 2", statusLedgerCount)
		}

		// reserved batch cannot be placed on HOLD -> 409 INVALID_STATE_TRANSITION
		var reservedBatchID uuid.UUID
		if err := pool.QueryRow(ctx, `
			INSERT INTO inventory_batches (location_id, product_id, batch_no, status, qty_on_hand, qty_reserved, version)
			VALUES ($1, $2, 'LOT-HLD-RES', 'AVAILABLE', 10, 3, 1)
			RETURNING id
		`, locID, prodID).Scan(&reservedBatchID); err != nil {
			t.Fatalf("seed reserved batch: %v", err)
		}
		_, err = uc.UpdateBatchStatus(ctx, domain.UpdateBatchStatusCommand{
			BatchID: reservedBatchID,
			Status:  domain.BatchStatusHold,
		})
		appErr, ok = domain.AsAppError(err)
		if !ok || appErr.Code != domain.ErrCodeInvalidStateTransition || appErr.HTTPStatus != 409 {
			t.Fatalf("expected 409 INVALID_STATE_TRANSITION for reserved batch, got: %v", err)
		}

		// sibling batch conflict -> 409 INVALID_STATE_TRANSITION
		var siblingHoldID uuid.UUID
		if err := pool.QueryRow(ctx, `
			INSERT INTO inventory_batches (location_id, product_id, batch_no, status, qty_on_hand, qty_reserved, version)
			VALUES ($1, $2, 'LOT-HLD-FREE', 'HOLD', 5, 0, 1)
			RETURNING id
		`, locID, prodID).Scan(&siblingHoldID); err != nil {
			t.Fatalf("seed sibling batch: %v", err)
		}
		_, err = uc.UpdateBatchStatus(ctx, domain.UpdateBatchStatusCommand{
			BatchID: siblingHoldID,
			Status:  domain.BatchStatusAvailable,
		})
		appErr, ok = domain.AsAppError(err)
		if !ok || appErr.Code != domain.ErrCodeInvalidStateTransition || appErr.HTTPStatus != 409 {
			t.Fatalf("expected 409 INVALID_STATE_TRANSITION on sibling conflict, got: %v", err)
		}

		// unknown batch -> 404 NOT_FOUND
		_, err = uc.UpdateBatchStatus(ctx, domain.UpdateBatchStatusCommand{
			BatchID: uuid.New(),
			Status:  domain.BatchStatusHold,
		})
		appErr, ok = domain.AsAppError(err)
		if !ok || appErr.Code != domain.ErrCodeNotFound || appErr.HTTPStatus != 404 {
			t.Fatalf("expected 404 NOT_FOUND, got: %v", err)
		}

		// invalid status -> 400 VALIDATION_ERROR
		_, err = uc.UpdateBatchStatus(ctx, domain.UpdateBatchStatusCommand{
			BatchID: freeBatchID,
			Status:  domain.BatchStatus("QUARANTINE"),
		})
		appErr, ok = domain.AsAppError(err)
		if !ok || appErr.Code != domain.ErrCodeValidationError || appErr.HTTPStatus != 400 {
			t.Fatalf("expected 400 VALIDATION_ERROR, got: %v", err)
		}
	})
}
