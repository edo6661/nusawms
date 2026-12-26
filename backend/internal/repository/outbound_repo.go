package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nusawms/wms-backend/internal/domain"
	"github.com/nusawms/wms-backend/internal/repository/sqlcgen"
)

type PostgresOutboundRepository struct {
	pool *pgxpool.Pool
}

func NewPostgresOutboundRepository(pool *pgxpool.Pool) *PostgresOutboundRepository {
	return &PostgresOutboundRepository{pool: pool}
}

func (r *PostgresOutboundRepository) GetProductBasicByID(ctx context.Context, id uuid.UUID) (*domain.ProductBasic, error) {
	q := getQuerier(ctx, r.pool)
	row, err := q.GetProductBasicByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.NewNotFoundError("product", id.String())
		}
		return nil, fmt.Errorf("get product by id: %w", err)
	}
	return &domain.ProductBasic{
		ID:   row.ID,
		SKU:  row.Sku,
		Name: row.Name,
	}, nil
}

func (r *PostgresOutboundRepository) GetOutboundOrderIDByIdempotencyKey(ctx context.Context, key string) (uuid.UUID, bool, error) {
	q := getQuerier(ctx, r.pool)
	id, err := q.GetOutboundOrderIDByIdempotencyKey(ctx, pgtype.Text{String: key, Valid: true})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return uuid.Nil, false, nil
		}
		return uuid.Nil, false, fmt.Errorf("get outbound order by idempotency key: %w", err)
	}
	return id, true, nil
}

func (r *PostgresOutboundRepository) InsertOutboundOrder(
	ctx context.Context,
	orderNo string,
	status domain.OutboundOrderStatus,
	idempotencyKey *string,
) (*domain.OutboundOrderSummary, error) {
	q := getQuerier(ctx, r.pool)
	var keyParam pgtype.Text
	if idempotencyKey != nil {
		keyParam = pgtype.Text{String: *idempotencyKey, Valid: true}
	}

	row, err := q.InsertOutboundOrder(ctx, sqlcgen.InsertOutboundOrderParams{
		OrderNo:        orderNo,
		Status:         string(status),
		IdempotencyKey: keyParam,
	})
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" && idempotencyKey != nil {
			return nil, domain.ErrIdempotencyKeyConflict
		}
		return nil, fmt.Errorf("insert outbound order: %w", err)
	}

	return &domain.OutboundOrderSummary{
		ID:             row.ID,
		OrderNo:        row.OrderNo,
		Status:         domain.OutboundOrderStatus(row.Status),
		TrackingNumber: textPtr(row.TrackingNumber),
		CreatedAt:      row.CreatedAt.Time.In(domain.WIBLocation()),
		UpdatedAt:      row.UpdatedAt.Time.In(domain.WIBLocation()),
	}, nil
}

func (r *PostgresOutboundRepository) LockOutboundOrderForUpdate(ctx context.Context, orderID uuid.UUID) (*domain.OutboundOrderSummary, error) {
	q := getQuerier(ctx, r.pool)
	row, err := q.LockOutboundOrderForUpdate(ctx, orderID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.NewNotFoundError("outbound_order", orderID.String())
		}
		return nil, fmt.Errorf("lock outbound order: %w", err)
	}
	return &domain.OutboundOrderSummary{
		ID:             row.ID,
		OrderNo:        row.OrderNo,
		Status:         domain.OutboundOrderStatus(row.Status),
		TrackingNumber: textPtr(row.TrackingNumber),
		CreatedAt:      row.CreatedAt.Time.In(domain.WIBLocation()),
		UpdatedAt:      row.UpdatedAt.Time.In(domain.WIBLocation()),
	}, nil
}

func (r *PostgresOutboundRepository) UpdateOutboundOrderStatus(
	ctx context.Context,
	orderID uuid.UUID,
	status domain.OutboundOrderStatus,
	trackingNumber *string,
) error {
	q := getQuerier(ctx, r.pool)
	var tracking pgtype.Text
	if trackingNumber != nil {
		tracking = pgtype.Text{String: *trackingNumber, Valid: true}
	}
	if err := q.UpdateOutboundOrderStatus(ctx, sqlcgen.UpdateOutboundOrderStatusParams{
		ID:             orderID,
		Status:         string(status),
		TrackingNumber: tracking,
	}); err != nil {
		return fmt.Errorf("update outbound order status: %w", err)
	}
	return nil
}

func (r *PostgresOutboundRepository) ListOutboundOrders(ctx context.Context, filter domain.OutboundOrderFilter) ([]domain.OutboundOrderSummary, int64, error) {
	q := getQuerier(ctx, r.pool)
	var statusParam pgtype.Text
	if filter.Status != nil {
		statusParam = pgtype.Text{String: string(*filter.Status), Valid: true}
	}

	total, err := q.CountOutboundOrders(ctx, statusParam)
	if err != nil {
		return nil, 0, fmt.Errorf("count outbound orders: %w", err)
	}

	offset := (filter.Page - 1) * filter.Limit
	rows, err := q.ListOutboundOrders(ctx, sqlcgen.ListOutboundOrdersParams{
		Status: statusParam,
		Limit:  int32(filter.Limit),
		Offset: int32(offset),
	})
	if err != nil {
		return nil, 0, fmt.Errorf("list outbound orders: %w", err)
	}

	out := make([]domain.OutboundOrderSummary, 0, len(rows))
	for _, row := range rows {
		out = append(out, domain.OutboundOrderSummary{
			ID:             row.ID,
			OrderNo:        row.OrderNo,
			Status:         domain.OutboundOrderStatus(row.Status),
			TrackingNumber: textPtr(row.TrackingNumber),
			ItemCount:      int(row.ItemCount),
			TotalRequested: int(row.TotalRequested),
			TotalAllocated: int(row.TotalAllocated),
			TotalPicked:    int(row.TotalPicked),
			CreatedAt:      row.CreatedAt.Time.In(domain.WIBLocation()),
			UpdatedAt:      row.UpdatedAt.Time.In(domain.WIBLocation()),
		})
	}
	return out, total, nil
}

func (r *PostgresOutboundRepository) GetOutboundOrderDetail(ctx context.Context, orderID uuid.UUID) (*domain.OutboundOrderDetail, error) {
	q := getQuerier(ctx, r.pool)
	header, err := q.GetOutboundOrderHeader(ctx, orderID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.NewNotFoundError("outbound_order", orderID.String())
		}
		return nil, fmt.Errorf("get outbound order header: %w", err)
	}

	itemRows, err := q.ListOutboundOrderItems(ctx, orderID)
	if err != nil {
		return nil, fmt.Errorf("list outbound order items: %w", err)
	}

	allocRows, err := q.ListOutboundOrderAllocations(ctx, orderID)
	if err != nil {
		return nil, fmt.Errorf("list outbound order allocations: %w", err)
	}

	allocsByItem := make(map[uuid.UUID][]domain.OutboundAllocationDetail, len(itemRows))
	for _, a := range allocRows {
		var expStr *string
		if a.ExpiryDate.Valid {
			formatted := a.ExpiryDate.Time.Format("2006-01-02")
			expStr = &formatted
		}
		allocsByItem[a.OutboundItemID] = append(allocsByItem[a.OutboundItemID], domain.OutboundAllocationDetail{
			ID:           a.ID,
			BatchID:      a.BatchID,
			BatchNo:      a.BatchNo,
			ExpiryDate:   expStr,
			LocationID:   a.LocationID,
			LocationCode: a.LocationCode,
			Zone:         a.Zone,
			Aisle:        a.Aisle,
			Rack:         a.Rack,
			Bin:          a.Bin,
			QtyAllocated: int(a.QtyAllocated),
			QtyPicked:    int(a.QtyPicked),
			Status:       domain.OutboundAllocationStatus(a.Status),
		})
	}

	items := make([]domain.OutboundItemDetail, 0, len(itemRows))
	for _, it := range itemRows {
		allocs := allocsByItem[it.ID]
		if allocs == nil {
			allocs = []domain.OutboundAllocationDetail{}
		}
		items = append(items, domain.OutboundItemDetail{
			ID:           it.ID,
			ProductID:    it.ProductID,
			SKU:          it.Sku,
			ProductName:  it.ProductName,
			QtyRequested: int(it.QtyRequested),
			QtyAllocated: int(it.QtyAllocated),
			QtyPicked:    int(it.QtyPicked),
			Allocations:  allocs,
		})
	}

	return &domain.OutboundOrderDetail{
		ID:             header.ID,
		OrderNo:        header.OrderNo,
		Status:         domain.OutboundOrderStatus(header.Status),
		TrackingNumber: textPtr(header.TrackingNumber),
		IdempotencyKey: textPtr(header.IdempotencyKey),
		ItemCount:      int(header.ItemCount),
		TotalRequested: int(header.TotalRequested),
		TotalAllocated: int(header.TotalAllocated),
		TotalPicked:    int(header.TotalPicked),
		CreatedAt:      header.CreatedAt.Time.In(domain.WIBLocation()),
		UpdatedAt:      header.UpdatedAt.Time.In(domain.WIBLocation()),
		Items:          items,
	}, nil
}

func (r *PostgresOutboundRepository) LockFEFOEligibleBatches(ctx context.Context, productID uuid.UUID) ([]domain.FEFOEligibleBatch, error) {
	q := getQuerier(ctx, r.pool)
	rows, err := q.LockFEFOEligibleBatches(ctx, productID)
	if err != nil {
		return nil, fmt.Errorf("lock fefo eligible batches: %w", err)
	}

	out := make([]domain.FEFOEligibleBatch, 0, len(rows))
	for _, row := range rows {
		var exp *time.Time
		if row.ExpiryDate.Valid {
			t := row.ExpiryDate.Time
			exp = &t
		}
		out = append(out, domain.FEFOEligibleBatch{
			ID:           row.ID,
			LocationID:   row.LocationID,
			ProductID:    row.ProductID,
			BatchNo:      row.BatchNo,
			ExpiryDate:   exp,
			QtyOnHand:    int(row.QtyOnHand),
			QtyReserved:  int(row.QtyReserved),
			QtyAvailable: int(row.QtyAvailable),
		})
	}
	return out, nil
}

func (r *PostgresOutboundRepository) InsertOutboundItem(ctx context.Context, orderID, productID uuid.UUID, qtyRequested, qtyAllocated int) (uuid.UUID, error) {
	q := getQuerier(ctx, r.pool)
	id, err := q.InsertOutboundItem(ctx, sqlcgen.InsertOutboundItemParams{
		OutboundOrderID: orderID,
		ProductID:       productID,
		QtyRequested:    int32(qtyRequested),
		QtyAllocated:    int32(qtyAllocated),
	})
	if err != nil {
		return uuid.Nil, fmt.Errorf("insert outbound item: %w", err)
	}
	return id, nil
}

func (r *PostgresOutboundRepository) InsertOutboundAllocation(
	ctx context.Context,
	itemID, batchID, locationID uuid.UUID,
	qtyAllocated int,
	status domain.OutboundAllocationStatus,
) error {
	q := getQuerier(ctx, r.pool)
	if err := q.InsertOutboundAllocation(ctx, sqlcgen.InsertOutboundAllocationParams{
		OutboundItemID: itemID,
		BatchID:        batchID,
		LocationID:     locationID,
		QtyAllocated:   int32(qtyAllocated),
		Status:         string(status),
	}); err != nil {
		return fmt.Errorf("insert outbound allocation: %w", err)
	}
	return nil
}

func (r *PostgresOutboundRepository) ReserveBatchStock(ctx context.Context, batchID uuid.UUID, qty int) (int, error) {
	q := getQuerier(ctx, r.pool)
	availBefore, err := q.ReserveBatchStock(ctx, sqlcgen.ReserveBatchStockParams{
		ID:          batchID,
		QtyReserved: int32(qty),
	})
	if err != nil {
		return 0, fmt.Errorf("reserve batch stock: %w", err)
	}
	return int(availBefore), nil
}

func (r *PostgresOutboundRepository) MarkOrderItemsAndAllocationsPicked(ctx context.Context, orderID uuid.UUID) error {
	q := getQuerier(ctx, r.pool)
	if err := q.MarkOutboundItemsPicked(ctx, orderID); err != nil {
		return fmt.Errorf("mark outbound items picked: %w", err)
	}
	if err := q.MarkOutboundAllocationsPicked(ctx, orderID); err != nil {
		return fmt.Errorf("mark outbound allocations picked: %w", err)
	}
	return nil
}

func (r *PostgresOutboundRepository) ListOrderAllocationsAndLockBatches(ctx context.Context, orderID uuid.UUID) ([]domain.AllocationMutationTarget, error) {
	q := getQuerier(ctx, r.pool)
	rows, err := q.ListOrderAllocationsForBatchLock(ctx, orderID)
	if err != nil {
		return nil, fmt.Errorf("list order allocations for lock: %w", err)
	}
	if len(rows) == 0 {
		return []domain.AllocationMutationTarget{}, nil
	}

	batchIDs := make([]uuid.UUID, 0, len(rows))
	seen := make(map[uuid.UUID]struct{}, len(rows))
	targets := make([]domain.AllocationMutationTarget, 0, len(rows))
	for _, row := range rows {
		if _, ok := seen[row.BatchID]; !ok {
			seen[row.BatchID] = struct{}{}
			batchIDs = append(batchIDs, row.BatchID)
		}
		targets = append(targets, domain.AllocationMutationTarget{
			AllocationID: row.AllocationID,
			BatchID:      row.BatchID,
			LocationID:   row.LocationID,
			ProductID:    row.ProductID,
			QtyAllocated: int(row.QtyAllocated),
		})
	}

	// the query locks in the same order as LockFEFOEligibleBatches to prevent 40P01 deadlocks
	if _, err := q.LockInventoryBatchesByIDs(ctx, batchIDs); err != nil {
		return nil, fmt.Errorf("lock inventory batches: %w", err)
	}
	return targets, nil
}

func (r *PostgresOutboundRepository) DispatchBatchStock(ctx context.Context, batchID uuid.UUID, qty int) (int, error) {
	q := getQuerier(ctx, r.pool)
	onHandBefore, err := q.DispatchBatchStock(ctx, sqlcgen.DispatchBatchStockParams{
		ID:        batchID,
		QtyOnHand: int32(qty),
	})
	if err != nil {
		return 0, fmt.Errorf("dispatch batch stock: %w", err)
	}
	return int(onHandBefore), nil
}

func (r *PostgresOutboundRepository) ReleaseBatchStock(ctx context.Context, batchID uuid.UUID, qty int) (int, error) {
	q := getQuerier(ctx, r.pool)
	availBefore, err := q.ReleaseBatchStock(ctx, sqlcgen.ReleaseBatchStockParams{
		ID:          batchID,
		QtyReserved: int32(qty),
	})
	if err != nil {
		return 0, fmt.Errorf("release batch stock: %w", err)
	}
	return int(availBefore), nil
}

func (r *PostgresOutboundRepository) UpdateOrderAllocationsStatus(ctx context.Context, orderID uuid.UUID, status domain.OutboundAllocationStatus) error {
	q := getQuerier(ctx, r.pool)
	if err := q.UpdateOrderAllocationsStatus(ctx, sqlcgen.UpdateOrderAllocationsStatusParams{
		OutboundOrderID: orderID,
		Status:          string(status),
	}); err != nil {
		return fmt.Errorf("update order allocations status: %w", err)
	}
	return nil
}

func (r *PostgresOutboundRepository) InsertOutboxEvent(
	ctx context.Context,
	aggregateType string,
	aggregateID uuid.UUID,
	eventType domain.OutboxEventType,
	payload []byte,
) (uuid.UUID, error) {
	q := getQuerier(ctx, r.pool)
	id, err := q.InsertOutboxEvent(ctx, sqlcgen.InsertOutboxEventParams{
		AggregateType: aggregateType,
		AggregateID:   aggregateID,
		EventType:     string(eventType),
		Payload:       payload,
	})
	if err != nil {
		return uuid.Nil, fmt.Errorf("insert outbox event: %w", err)
	}
	return id, nil
}

func (r *PostgresOutboundRepository) InsertStockLedger(ctx context.Context, params domain.CreateLedgerEntryParams) error {
	return insertStockLedger(ctx, getQuerier(ctx, r.pool), params)
}

func textPtr(t pgtype.Text) *string {
	if !t.Valid {
		return nil
	}
	s := t.String
	return &s
}
