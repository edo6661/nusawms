package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nusawms/wms-backend/internal/domain"
	"github.com/nusawms/wms-backend/internal/infrastructure"
)

type seedLocation struct {
	Code        string
	Zone        string
	Aisle       string
	Rack        string
	Bin         string
	MaxCapacity int
	Type        domain.LocationType
}

type seedProduct struct {
	SKU               string
	Barcode           string
	Name              string
	MinStockThreshold int
}

type seedBatch struct {
	LocationCode    string
	SKU             string
	BatchNo         string
	ExpiryOffsetDay *int
	Status          domain.BatchStatus
	QtyOnHand       int
	QtyReserved     int
	SeededAtOffsetH int
}

func intPtr(v int) *int { return &v }

func main() {
	reset := flag.Bool("reset", false, "clear mutable demo tables before re-seeding")
	flag.Parse()

	if err := run(*reset); err != nil {
		fmt.Fprintf(os.Stderr, "seed failed: %v\n", err)
		os.Exit(1)
	}
}

func run(reset bool) error {
	cfg, err := infrastructure.LoadConfig()
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	pool, err := infrastructure.NewPostgresPool(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	const maxAttempts = 5
	for attempt := 1; ; attempt++ {
		err := seedOnce(ctx, pool, reset)
		var pgErr *pgconn.PgError
		// visitors keep writing during the nightly reset, a deadlock victim simply starts over
		if attempt < maxAttempts && errors.As(err, &pgErr) && pgErr.Code == "40P01" {
			time.Sleep(time.Duration(attempt) * 200 * time.Millisecond)
			continue
		}
		return err
	}
}

func seedOnce(ctx context.Context, pool *pgxpool.Pool, reset bool) error {
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return fmt.Errorf("begin seed tx: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	if reset {
		if err := resetMutableTables(ctx, tx); err != nil {
			return err
		}
	}

	locIDs, err := seedLocations(ctx, tx)
	if err != nil {
		return err
	}

	prodIDs, err := seedProducts(ctx, tx)
	if err != nil {
		return err
	}

	todayWIB := domain.TodayWIB(time.Now())
	batchIDs, err := seedBatches(ctx, tx, locIDs, prodIDs, todayWIB)
	if err != nil {
		return err
	}

	if err := seedOutboundOrders(ctx, tx, locIDs, prodIDs, batchIDs, todayWIB); err != nil {
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit seed tx: %w", err)
	}

	mode := "idempotent"
	if reset {
		mode = "reset+seed"
	}
	fmt.Printf("NusaWMS seed (%s) completed for WIB date %s (%d locations, %d products)\n",
		mode, todayWIB.Format("2006-01-02"), len(locIDs), len(prodIDs))
	return nil
}

func resetMutableTables(ctx context.Context, tx pgx.Tx) error {
	stmts := []string{
		// block writers first, a row inserted between two deletes would break the foreign keys
		`LOCK TABLE outbound_orders, outbound_items, outbound_allocations, inventory_batches,
			stock_ledger, outbox_events, processed_events, dead_letter_events IN EXCLUSIVE MODE`,
		"DELETE FROM dead_letter_events",
		"DELETE FROM processed_events",
		"DELETE FROM outbox_events",
		"DELETE FROM outbound_allocations",
		"DELETE FROM outbound_items",
		"DELETE FROM outbound_orders",
		"DELETE FROM stock_ledger",
		"DELETE FROM inventory_batches",
	}
	for _, stmt := range stmts {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return fmt.Errorf("reset table (%s): %w", stmt, err)
		}
	}
	return nil
}

func seedLocations(ctx context.Context, tx pgx.Tx) (map[string]uuid.UUID, error) {
	locations := []seedLocation{
		{"ZN-A-R01-B01", "ZN-A", "A01", "R01", "B01", 100, domain.LocationTypeStorage},
		{"ZN-A-R01-B02", "ZN-A", "A01", "R01", "B02", 80, domain.LocationTypeStorage},
		{"ZN-A-R01-B03", "ZN-A", "A01", "R01", "B03", 80, domain.LocationTypeStorage},
		{"ZN-A-R02-B01", "ZN-A", "A01", "R02", "B01", 60, domain.LocationTypeStorage},
		{"ZN-A-R02-B02", "ZN-A", "A01", "R02", "B02", 100, domain.LocationTypeStorage},
		{"ZN-A-R02-B03", "ZN-A", "A01", "R02", "B03", 60, domain.LocationTypeStorage},
		{"ZN-B-R01-B01", "ZN-B", "A02", "R01", "B01", 100, domain.LocationTypeStorage},
		{"ZN-B-R01-B02", "ZN-B", "A02", "R01", "B02", 120, domain.LocationTypeStorage},
		{"ZN-B-R01-B03", "ZN-B", "A02", "R01", "B03", 100, domain.LocationTypeStorage},
		{"ZN-B-R02-B01", "ZN-B", "A02", "R02", "B01", 80, domain.LocationTypeStorage},
		{"ZN-B-R02-B02", "ZN-B", "A02", "R02", "B02", 80, domain.LocationTypeStorage},
		{"ZN-B-R02-B03", "ZN-B", "A02", "R02", "B03", 100, domain.LocationTypeStorage},
		{"ZN-C-R01-B01", "ZN-C", "A03", "R01", "B01", 50, domain.LocationTypeStorage},
		{"ZN-C-R01-B02", "ZN-C", "A03", "R01", "B02", 80, domain.LocationTypeStorage},
		{"ZN-C-PK1-B01", "ZN-C", "PK1", "PK1", "B01", 200, domain.LocationTypePacking},
	}

	out := make(map[string]uuid.UUID, len(locations))
	for _, l := range locations {
		var id uuid.UUID
		err := tx.QueryRow(ctx, `
			INSERT INTO locations (code, zone, aisle, rack, bin, max_capacity, location_type)
			VALUES ($1, $2, $3, $4, $5, $6, $7)
			ON CONFLICT (code) DO UPDATE
			SET zone = EXCLUDED.zone,
				aisle = EXCLUDED.aisle,
				rack = EXCLUDED.rack,
				bin = EXCLUDED.bin,
				max_capacity = EXCLUDED.max_capacity,
				location_type = EXCLUDED.location_type
			RETURNING id
		`, l.Code, l.Zone, l.Aisle, l.Rack, l.Bin, l.MaxCapacity, string(l.Type)).Scan(&id)
		if err != nil {
			return nil, fmt.Errorf("upsert location %s: %w", l.Code, err)
		}
		out[l.Code] = id
	}
	return out, nil
}

func seedProducts(ctx context.Context, tx pgx.Tx) (map[string]uuid.UUID, error) {
	products := []seedProduct{
		{"SKU-MED-001", "8991001000011", "Isotonic Saline Solution 500ml", 30},
		{"SKU-MED-002", "8991001000028", "Sterile Alcohol Swab Box", 25},
		{"SKU-FNB-001", "8991002000018", "UHT Oat Barista Blend 1L", 40},
		{"SKU-FNB-002", "8991002000025", "Cold-Brew Concentrate Pack", 20},
		{"SKU-IND-001", "8991003000015", "Thermal Shipping Label Roll", 50},
		{"SKU-IND-002", "8991003000022", "Heavy-Duty Corrugated Carton M", 40},
		{"SKU-IND-003", "8991003000039", "Barcode Ribbon Wax-Resin 110mm", 20},
		{"SKU-BATTLE-001", "8991009990001", "Chaos Lab Concurrency Test Unit", 5},
	}

	out := make(map[string]uuid.UUID, len(products))
	for _, p := range products {
		var id uuid.UUID
		err := tx.QueryRow(ctx, `
			INSERT INTO products (sku, barcode, name, base_unit, min_stock_threshold)
			VALUES ($1, $2, $3, 'PCS', $4)
			ON CONFLICT (sku) DO UPDATE
			SET barcode = EXCLUDED.barcode,
				name = EXCLUDED.name,
				min_stock_threshold = EXCLUDED.min_stock_threshold
			RETURNING id
		`, p.SKU, p.Barcode, p.Name, p.MinStockThreshold).Scan(&id)
		if err != nil {
			return nil, fmt.Errorf("upsert product %s: %w", p.SKU, err)
		}
		out[p.SKU] = id
	}
	return out, nil
}

func batchKey(locCode, sku, batchNo string, status domain.BatchStatus) string {
	return locCode + "|" + sku + "|" + batchNo + "|" + string(status)
}

func seedBatches(
	ctx context.Context,
	tx pgx.Tx,
	locIDs map[string]uuid.UUID,
	prodIDs map[string]uuid.UUID,
	todayWIB time.Time,
) (map[string]uuid.UUID, error) {
	batches := []seedBatch{
		// ZN-A-R01-B01: 92/100 (92% CRITICAL), includes +4d near-expiry critical
		{"ZN-A-R01-B01", "SKU-MED-001", "LOT-MED-A01", intPtr(4), domain.BatchStatusAvailable, 42, 10, 48},
		{"ZN-A-R01-B01", "SKU-MED-001", "LOT-MED-A02", intPtr(45), domain.BatchStatusAvailable, 50, 0, 36},
		// ZN-A-R01-B02: 60/80 (75% WARNING), includes -3d expired (FEFO excluded) + +60d healthy
		{"ZN-A-R01-B02", "SKU-MED-002", "LOT-MED-EXP", intPtr(-3), domain.BatchStatusAvailable, 20, 0, 72},
		{"ZN-A-R01-B02", "SKU-MED-002", "LOT-MED-B02", intPtr(60), domain.BatchStatusAvailable, 40, 0, 30},
		// ZN-A-R01-B03: 36/80 (45% NORMAL), +18d near-expiry warning
		{"ZN-A-R01-B03", "SKU-FNB-002", "LOT-FNB-W18", intPtr(18), domain.BatchStatusAvailable, 36, 0, 28},
		// ZN-A-R02-B01: 48/60 (80% WARNING), HOLD quarantine batch occupies rack
		{"ZN-A-R02-B01", "SKU-MED-001", "LOT-MED-QRT", intPtr(12), domain.BatchStatusHold, 28, 0, 26},
		{"ZN-A-R02-B01", "SKU-MED-002", "LOT-MED-B03", intPtr(75), domain.BatchStatusAvailable, 20, 0, 24},
		// ZN-A-R02-B02: 50/100 (50% NORMAL), FEFO earliest (+6d) & later (+90d)
		{"ZN-A-R02-B02", "SKU-FNB-001", "LOT-FNB-E06", intPtr(6), domain.BatchStatusAvailable, 20, 8, 22},
		{"ZN-A-R02-B02", "SKU-FNB-001", "LOT-FNB-L90", intPtr(90), domain.BatchStatusAvailable, 30, 0, 20},
		// ZN-A-R02-B03: 18/60 (30% NORMAL)
		{"ZN-A-R02-B03", "SKU-FNB-002", "LOT-FNB-C01", intPtr(55), domain.BatchStatusAvailable, 18, 0, 18},
		// ZN-B-R01-B01: 95/100 (95% CRITICAL) — instant test bin for 409 LOCATION_CAPACITY_EXCEEDED
		{"ZN-B-R01-B01", "SKU-IND-001", "LOT-IND-CAP", nil, domain.BatchStatusAvailable, 95, 0, 16},
		// ZN-B-R01-B02: 60/120 (50% NORMAL) — non-perishable
		{"ZN-B-R01-B02", "SKU-IND-001", "LOT-IND-002", nil, domain.BatchStatusAvailable, 60, 12, 15},
		// ZN-B-R01-B03: 75/100 (75% WARNING) — non-perishable (post-dispatch baseline)
		{"ZN-B-R01-B03", "SKU-IND-002", "LOT-IND-003", nil, domain.BatchStatusAvailable, 75, 0, 14},
		// ZN-B-R02-B01: 32/80 (40% NORMAL) — ambient perishable (+25d, +150d)
		{"ZN-B-R02-B01", "SKU-FNB-001", "LOT-FNB-A25", intPtr(25), domain.BatchStatusAvailable, 12, 0, 12},
		{"ZN-B-R02-B01", "SKU-FNB-001", "LOT-FNB-A150", intPtr(150), domain.BatchStatusAvailable, 20, 0, 11},
		// ZN-B-R02-B02: 20/80 (25% NORMAL)
		{"ZN-B-R02-B02", "SKU-IND-003", "LOT-IND-004", nil, domain.BatchStatusAvailable, 20, 0, 10},
		// ZN-C-R01-B01: Isolated Battle Arena (SKU-BATTLE-001 only, qty_on_hand = 5)
		{"ZN-C-R01-B01", "SKU-BATTLE-001", "LOT-BATTLE-01", intPtr(30), domain.BatchStatusAvailable, 5, 0, 8},
		// ZN-C-R01-B02: 16/80 (20% NORMAL)
		{"ZN-C-R01-B02", "SKU-IND-003", "LOT-IND-STG", nil, domain.BatchStatusAvailable, 16, 0, 6},
	}

	out := make(map[string]uuid.UUID, len(batches))
	nowWIB := time.Now().In(domain.WIBLocation())

	for _, b := range batches {
		locID := locIDs[b.LocationCode]
		prodID := prodIDs[b.SKU]

		var expiry any
		if b.ExpiryOffsetDay != nil {
			expiry = todayWIB.AddDate(0, 0, *b.ExpiryOffsetDay).Format("2006-01-02")
		}

		var batchID uuid.UUID
		err := tx.QueryRow(ctx, `
			INSERT INTO inventory_batches (location_id, product_id, batch_no, expiry_date, status, qty_on_hand, qty_reserved)
			VALUES ($1, $2, $3, $4, $5, $6, $7)
			ON CONFLICT (location_id, product_id, batch_no, status) DO NOTHING
			RETURNING id
		`, locID, prodID, b.BatchNo, expiry, string(b.Status), b.QtyOnHand, b.QtyReserved).Scan(&batchID)

		inserted := true
		if errors.Is(err, pgx.ErrNoRows) {
			inserted = false
			err = tx.QueryRow(ctx, `
				SELECT id FROM inventory_batches
				WHERE location_id = $1 AND product_id = $2 AND batch_no = $3 AND status = $4
			`, locID, prodID, b.BatchNo, string(b.Status)).Scan(&batchID)
		}
		if err != nil {
			return nil, fmt.Errorf("upsert batch %s/%s: %w", b.LocationCode, b.BatchNo, err)
		}

		out[batchKey(b.LocationCode, b.SKU, b.BatchNo, b.Status)] = batchID

		if inserted {
			createdAt := nowWIB.Add(-time.Duration(b.SeededAtOffsetH) * time.Hour)
			initialQty := b.QtyOnHand
			// LOT-IND-003 had 85 received before OUT-DEMO-0003 dispatched 10 units
			if b.BatchNo == "LOT-IND-003" {
				initialQty = 85
			}
			_, err = tx.Exec(ctx, `
				INSERT INTO stock_ledger (
					location_id, product_id, batch_id, movement_type,
					qty_change, qty_before, qty_after, reference_id, notes, created_by, created_at
				)
				VALUES ($1, $2, $3, 'RECEIVE_PUTAWAY', $4, 0, $4, $5, $6, $7, $8)
			`, locID, prodID, batchID, initialQty, "RCV-SEED-"+b.BatchNo, "Baseline demo stock", domain.DefaultDemoActor, createdAt)
			if err != nil {
				return nil, fmt.Errorf("insert seed ledger for %s: %w", b.BatchNo, err)
			}
		}
	}

	return out, nil
}

func seedOutboundOrders(
	ctx context.Context,
	tx pgx.Tx,
	locIDs map[string]uuid.UUID,
	prodIDs map[string]uuid.UUID,
	batchIDs map[string]uuid.UUID,
	_ time.Time,
) error {
	nowWIB := time.Now().In(domain.WIBLocation())

	// 1. OUT-DEMO-0001 (ALLOCATED): ready for instant Scan & Pack or Cancel demo
	if orderID, inserted, err := insertOrderIfNew(ctx, tx, "OUT-DEMO-0001", domain.OutboundOrderStatusAllocated, nil, nowWIB.Add(-3*time.Hour)); err != nil {
		return err
	} else if inserted {
		item1ID, err := insertOutboundItem(ctx, tx, orderID, prodIDs["SKU-MED-001"], 10, 10, 0)
		if err != nil {
			return err
		}
		b1 := batchIDs[batchKey("ZN-A-R01-B01", "SKU-MED-001", "LOT-MED-A01", domain.BatchStatusAvailable)]
		if err := insertAllocation(ctx, tx, item1ID, b1, locIDs["ZN-A-R01-B01"], 10, 0, domain.OutboundAllocationStatusReserved); err != nil {
			return err
		}
		if err := insertLedger(ctx, tx, locIDs["ZN-A-R01-B01"], prodIDs["SKU-MED-001"], b1, domain.MovementTypeReserve, -10, 42, 32, "OUT-DEMO-0001", "FEFO reservation", nowWIB.Add(-3*time.Hour)); err != nil {
			return err
		}

		item2ID, err := insertOutboundItem(ctx, tx, orderID, prodIDs["SKU-IND-001"], 12, 12, 0)
		if err != nil {
			return err
		}
		b2 := batchIDs[batchKey("ZN-B-R01-B02", "SKU-IND-001", "LOT-IND-002", domain.BatchStatusAvailable)]
		if err := insertAllocation(ctx, tx, item2ID, b2, locIDs["ZN-B-R01-B02"], 12, 0, domain.OutboundAllocationStatusReserved); err != nil {
			return err
		}
		if err := insertLedger(ctx, tx, locIDs["ZN-B-R01-B02"], prodIDs["SKU-IND-001"], b2, domain.MovementTypeReserve, -12, 60, 48, "OUT-DEMO-0001", "FEFO reservation", nowWIB.Add(-3*time.Hour)); err != nil {
			return err
		}
	}

	// 2. OUT-DEMO-0002 (PICKED): ready for instant Dispatch & Circuit Breaker demo
	if orderID, inserted, err := insertOrderIfNew(ctx, tx, "OUT-DEMO-0002", domain.OutboundOrderStatusPicked, nil, nowWIB.Add(-2*time.Hour)); err != nil {
		return err
	} else if inserted {
		itemID, err := insertOutboundItem(ctx, tx, orderID, prodIDs["SKU-FNB-001"], 8, 8, 8)
		if err != nil {
			return err
		}
		b := batchIDs[batchKey("ZN-A-R02-B02", "SKU-FNB-001", "LOT-FNB-E06", domain.BatchStatusAvailable)]
		if err := insertAllocation(ctx, tx, itemID, b, locIDs["ZN-A-R02-B02"], 8, 8, domain.OutboundAllocationStatusPicked); err != nil {
			return err
		}
		if err := insertLedger(ctx, tx, locIDs["ZN-A-R02-B02"], prodIDs["SKU-FNB-001"], b, domain.MovementTypeReserve, -8, 20, 12, "OUT-DEMO-0002", "FEFO reservation", nowWIB.Add(-2*time.Hour)); err != nil {
			return err
		}
	}

	// 3. OUT-DEMO-0003 (DISPATCHED): historical dispatched order with complete ledger trail
	tracking := "NSX-DEMO-884210"
	if orderID, inserted, err := insertOrderIfNew(ctx, tx, "OUT-DEMO-0003", domain.OutboundOrderStatusDispatched, &tracking, nowWIB.Add(-4*time.Hour)); err != nil {
		return err
	} else if inserted {
		itemID, err := insertOutboundItem(ctx, tx, orderID, prodIDs["SKU-IND-002"], 10, 10, 10)
		if err != nil {
			return err
		}
		b := batchIDs[batchKey("ZN-B-R01-B03", "SKU-IND-002", "LOT-IND-003", domain.BatchStatusAvailable)]
		if err := insertAllocation(ctx, tx, itemID, b, locIDs["ZN-B-R01-B03"], 10, 10, domain.OutboundAllocationStatusDispatched); err != nil {
			return err
		}
		if err := insertLedger(ctx, tx, locIDs["ZN-B-R01-B03"], prodIDs["SKU-IND-002"], b, domain.MovementTypeReserve, -10, 85, 75, "OUT-DEMO-0003", "FEFO reservation", nowWIB.Add(-5*time.Hour)); err != nil {
			return err
		}
		if err := insertLedger(ctx, tx, locIDs["ZN-B-R01-B03"], prodIDs["SKU-IND-002"], b, domain.MovementTypeDispatch, -10, 85, 75, "OUT-DEMO-0003", "Dispatched via NSX-DEMO-884210", nowWIB.Add(-4*time.Hour)); err != nil {
			return err
		}
	}

	return nil
}

func insertOrderIfNew(ctx context.Context, tx pgx.Tx, orderNo string, status domain.OutboundOrderStatus, tracking *string, createdAt time.Time) (uuid.UUID, bool, error) {
	var id uuid.UUID
	err := tx.QueryRow(ctx, `
		INSERT INTO outbound_orders (order_no, status, tracking_number, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $4)
		ON CONFLICT (order_no) DO NOTHING
		RETURNING id
	`, orderNo, string(status), tracking, createdAt).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, false, nil
	}
	if err != nil {
		return uuid.Nil, false, fmt.Errorf("insert order %s: %w", orderNo, err)
	}
	return id, true, nil
}

func insertOutboundItem(ctx context.Context, tx pgx.Tx, orderID, productID uuid.UUID, req, alloc, picked int) (uuid.UUID, error) {
	var id uuid.UUID
	err := tx.QueryRow(ctx, `
		INSERT INTO outbound_items (outbound_order_id, product_id, qty_requested, qty_allocated, qty_picked)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id
	`, orderID, productID, req, alloc, picked).Scan(&id)
	return id, err
}

func insertAllocation(ctx context.Context, tx pgx.Tx, itemID, batchID, locationID uuid.UUID, alloc, picked int, status domain.OutboundAllocationStatus) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO outbound_allocations (outbound_item_id, batch_id, location_id, qty_allocated, qty_picked, status)
		VALUES ($1, $2, $3, $4, $5, $6)
	`, itemID, batchID, locationID, alloc, picked, string(status))
	return err
}

func insertLedger(ctx context.Context, tx pgx.Tx, locID, prodID, batchID uuid.UUID, moveType domain.MovementType, delta, before, after int, refID, notes string, createdAt time.Time) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO stock_ledger (
			location_id, product_id, batch_id, movement_type,
			qty_change, qty_before, qty_after, reference_id, notes, created_by, created_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
	`, locID, prodID, batchID, string(moveType), delta, before, after, refID, notes, domain.DefaultDemoActor, createdAt)
	return err
}
