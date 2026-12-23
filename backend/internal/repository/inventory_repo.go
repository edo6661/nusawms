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

type PostgresInventoryRepository struct {
	pool *pgxpool.Pool
}

func NewPostgresInventoryRepository(pool *pgxpool.Pool) *PostgresInventoryRepository {
	return &PostgresInventoryRepository{pool: pool}
}

func (r *PostgresInventoryRepository) LockLocationByID(ctx context.Context, id uuid.UUID) (*domain.LocationCapacity, error) {
	q := getQuerier(ctx, r.pool)
	row, err := q.LockLocationByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.NewNotFoundError("location", id.String())
		}
		return nil, fmt.Errorf("lock location by id: %w", err)
	}
	return &domain.LocationCapacity{
		ID:          row.ID,
		Code:        row.Code,
		MaxCapacity: int(row.MaxCapacity),
	}, nil
}

func (r *PostgresInventoryRepository) GetProductBasicByID(ctx context.Context, id uuid.UUID) (*domain.ProductBasic, error) {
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

func (r *PostgresInventoryRepository) GetLocationOccupancy(ctx context.Context, locationID uuid.UUID) (int, error) {
	q := getQuerier(ctx, r.pool)
	occ, err := q.GetLocationOccupancy(ctx, locationID)
	if err != nil {
		return 0, fmt.Errorf("get location occupancy: %w", err)
	}
	return int(occ), nil
}

func (r *PostgresInventoryRepository) GetBatchByNaturalKeyForUpdate(
	ctx context.Context,
	locationID, productID uuid.UUID,
	batchNo string,
	status domain.BatchStatus,
) (*domain.BatchDetail, error) {
	q := getQuerier(ctx, r.pool)
	row, err := q.GetBatchByNaturalKeyForUpdate(ctx, sqlcgen.GetBatchByNaturalKeyForUpdateParams{
		LocationID: locationID,
		ProductID:  productID,
		BatchNo:    batchNo,
		Status:     string(status),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("get batch by natural key: %w", err)
	}
	detail := mapBatchRow(
		row.ID, row.LocationID, row.ProductID, "", "", row.BatchNo,
		row.ExpiryDate, row.Status, row.QtyOnHand, row.QtyReserved, row.QtyAvailable, row.Version, row.UpdatedAt,
	)
	return &detail, nil
}

func (r *PostgresInventoryRepository) InsertInventoryBatch(
	ctx context.Context,
	locationID, productID uuid.UUID,
	batchNo string,
	expiryDate *time.Time,
	status domain.BatchStatus,
	qtyOnHand int,
) (*domain.BatchDetail, error) {
	q := getQuerier(ctx, r.pool)
	var pgExpiry pgtype.Date
	if expiryDate != nil {
		pgExpiry = pgtype.Date{Time: *expiryDate, Valid: true}
	}
	row, err := q.InsertInventoryBatch(ctx, sqlcgen.InsertInventoryBatchParams{
		LocationID: locationID,
		ProductID:  productID,
		BatchNo:    batchNo,
		ExpiryDate: pgExpiry,
		Status:     string(status),
		QtyOnHand:  int32(qtyOnHand),
	})
	if err != nil {
		return nil, fmt.Errorf("insert inventory batch: %w", err)
	}
	detail := mapBatchRow(
		row.ID, row.LocationID, row.ProductID, "", "", row.BatchNo,
		row.ExpiryDate, row.Status, row.QtyOnHand, row.QtyReserved, row.QtyAvailable, row.Version, row.UpdatedAt,
	)
	return &detail, nil
}

func (r *PostgresInventoryRepository) IncrementBatchQtyOnHand(ctx context.Context, batchID uuid.UUID, delta int) (*domain.BatchDetail, error) {
	q := getQuerier(ctx, r.pool)
	row, err := q.IncrementBatchQtyOnHand(ctx, sqlcgen.IncrementBatchQtyOnHandParams{
		ID:        batchID,
		QtyOnHand: int32(delta),
	})
	if err != nil {
		return nil, fmt.Errorf("increment batch qty_on_hand: %w", err)
	}
	detail := mapBatchRow(
		row.ID, row.LocationID, row.ProductID, "", "", row.BatchNo,
		row.ExpiryDate, row.Status, row.QtyOnHand, row.QtyReserved, row.QtyAvailable, row.Version, row.UpdatedAt,
	)
	return &detail, nil
}

func (r *PostgresInventoryRepository) GetBatchDetailByID(ctx context.Context, batchID uuid.UUID) (*domain.BatchDetail, error) {
	q := getQuerier(ctx, r.pool)
	row, err := q.GetBatchDetailByID(ctx, batchID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.NewNotFoundError("batch", batchID.String())
		}
		return nil, fmt.Errorf("get batch detail by id: %w", err)
	}
	detail := mapBatchRow(
		row.ID, row.LocationID, row.ProductID, row.Sku, row.ProductName, row.BatchNo,
		row.ExpiryDate, row.Status, row.QtyOnHand, row.QtyReserved, row.QtyAvailable, row.Version, row.UpdatedAt,
	)
	return &detail, nil
}

func (r *PostgresInventoryRepository) GetBatchDetailByIDForUpdate(ctx context.Context, batchID uuid.UUID) (*domain.BatchDetail, error) {
	q := getQuerier(ctx, r.pool)
	row, err := q.GetBatchDetailByIDForUpdate(ctx, batchID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.NewNotFoundError("batch", batchID.String())
		}
		return nil, fmt.Errorf("lock batch detail by id: %w", err)
	}
	detail := mapBatchRow(
		row.ID, row.LocationID, row.ProductID, row.Sku, row.ProductName, row.BatchNo,
		row.ExpiryDate, row.Status, row.QtyOnHand, row.QtyReserved, row.QtyAvailable, row.Version, row.UpdatedAt,
	)
	return &detail, nil
}

func (r *PostgresInventoryRepository) UpdateBatchQtyOptimistic(
	ctx context.Context,
	batchID uuid.UUID,
	qtyOnHand int,
	expectedVersion int,
) (*domain.BatchDetail, bool, error) {
	q := getQuerier(ctx, r.pool)
	row, err := q.UpdateBatchQtyOptimistic(ctx, sqlcgen.UpdateBatchQtyOptimisticParams{
		ID:        batchID,
		QtyOnHand: int32(qtyOnHand),
		Version:   int32(expectedVersion),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, false, nil
		}
		return nil, false, fmt.Errorf("update batch qty optimistic: %w", err)
	}
	detail := mapBatchRow(
		row.ID, row.LocationID, row.ProductID, "", "", row.BatchNo,
		row.ExpiryDate, row.Status, row.QtyOnHand, row.QtyReserved, row.QtyAvailable, row.Version, row.UpdatedAt,
	)
	return &detail, true, nil
}

func (r *PostgresInventoryRepository) ExistsSiblingBatch(
	ctx context.Context,
	locationID, productID uuid.UUID,
	batchNo string,
	status domain.BatchStatus,
	excludeID uuid.UUID,
) (bool, error) {
	q := getQuerier(ctx, r.pool)
	exists, err := q.ExistsSiblingBatch(ctx, sqlcgen.ExistsSiblingBatchParams{
		LocationID: locationID,
		ProductID:  productID,
		BatchNo:    batchNo,
		Status:     string(status),
		ID:         excludeID,
	})
	if err != nil {
		return false, fmt.Errorf("exists sibling batch: %w", err)
	}
	return exists, nil
}

func (r *PostgresInventoryRepository) UpdateBatchStatus(
	ctx context.Context,
	batchID uuid.UUID,
	currentStatus, targetStatus domain.BatchStatus,
) (*domain.BatchDetail, error) {
	q := getQuerier(ctx, r.pool)
	row, err := q.UpdateBatchStatus(ctx, sqlcgen.UpdateBatchStatusParams{
		ID:     batchID,
		Status: string(targetStatus),
	})
	if err != nil {
		// guard against concurrent insert creating a sibling natural-key row before status flip commits
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return nil, domain.NewInvalidStateTransitionError(
				"batch",
				string(currentStatus),
				string(targetStatus),
				"sibling batch with target status already exists",
			)
		}
		return nil, fmt.Errorf("update batch status: %w", err)
	}
	detail := mapBatchRow(
		row.ID, row.LocationID, row.ProductID, "", "", row.BatchNo,
		row.ExpiryDate, row.Status, row.QtyOnHand, row.QtyReserved, row.QtyAvailable, row.Version, row.UpdatedAt,
	)
	return &detail, nil
}

func (r *PostgresInventoryRepository) InsertStockLedger(ctx context.Context, params domain.CreateLedgerEntryParams) error {
	return insertStockLedger(ctx, getQuerier(ctx, r.pool), params)
}

func insertStockLedger(ctx context.Context, q *sqlcgen.Queries, params domain.CreateLedgerEntryParams) error {
	var ref pgtype.Text
	if params.ReferenceID != nil {
		ref = pgtype.Text{String: *params.ReferenceID, Valid: true}
	}
	var notes pgtype.Text
	if params.Notes != nil {
		notes = pgtype.Text{String: *params.Notes, Valid: true}
	}
	if err := q.InsertStockLedger(ctx, sqlcgen.InsertStockLedgerParams{
		LocationID:   params.LocationID,
		ProductID:    params.ProductID,
		BatchID:      params.BatchID,
		MovementType: string(params.MovementType),
		QtyChange:    int32(params.QtyChange),
		QtyBefore:    int32(params.QtyBefore),
		QtyAfter:     int32(params.QtyAfter),
		ReferenceID:  ref,
		Notes:        notes,
		CreatedBy:    params.CreatedBy,
	}); err != nil {
		return fmt.Errorf("insert stock ledger: %w", err)
	}
	return nil
}

func mapBatchRow(
	id, locationID, productID uuid.UUID,
	sku, productName, batchNo string,
	expiryDate pgtype.Date,
	status string,
	qtyOnHand, qtyReserved, qtyAvailable, version int32,
	updatedAt pgtype.Timestamptz,
) domain.BatchDetail {
	var expiryStr *string
	var expiryTime *time.Time
	if expiryDate.Valid {
		t := expiryDate.Time
		formatted := t.Format("2006-01-02")
		expiryStr = &formatted
		expiryTime = &t
	}

	return domain.BatchDetail{
		ID:           id,
		LocationID:   locationID,
		ProductID:    productID,
		SKU:          sku,
		ProductName:  productName,
		BatchNo:      batchNo,
		ExpiryDate:   expiryStr,
		Status:       domain.BatchStatus(status),
		QtyOnHand:    int(qtyOnHand),
		QtyReserved:  int(qtyReserved),
		QtyAvailable: int(qtyAvailable),
		Version:      int(version),
		ExpiryAlert:  domain.ComputeExpiryAlert(expiryTime, domain.TodayWIB(time.Now())),
		UpdatedAt:    updatedAt.Time.In(domain.WIBLocation()),
	}
}
