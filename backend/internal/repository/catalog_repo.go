package repository

import (
	"context"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nusawms/wms-backend/internal/domain"
	"github.com/nusawms/wms-backend/internal/repository/sqlcgen"
)

type PostgresCatalogRepository struct {
	pool *pgxpool.Pool
}

func NewPostgresCatalogRepository(pool *pgxpool.Pool) *PostgresCatalogRepository {
	return &PostgresCatalogRepository{pool: pool}
}

func (r *PostgresCatalogRepository) ListLocations(ctx context.Context, filter domain.LocationFilter) ([]domain.LocationRackSummary, error) {
	q := getQuerier(ctx, r.pool)
	params := sqlcgen.ListLocationRackSummariesParams{}
	if filter.Zone != nil {
		params.Zone = pgtype.Text{String: *filter.Zone, Valid: true}
	}
	if filter.LocationType != nil {
		params.LocationType = pgtype.Text{String: string(*filter.LocationType), Valid: true}
	}

	rows, err := q.ListLocationRackSummaries(ctx, params)
	if err != nil {
		return nil, fmt.Errorf("list locations: %w", err)
	}

	out := make([]domain.LocationRackSummary, 0, len(rows))
	for _, row := range rows {
		out = append(out, mapLocationSummary(
			row.ID, row.Code, row.Zone, row.Aisle, row.Rack, row.Bin,
			int(row.MaxCapacity), row.LocationType, int(row.CurrentOccupancy),
			int(row.ActiveBatchCount), int(row.HoldBatchCount),
			int(row.NearExpiryCount), int(row.ExpiredCount),
		))
	}
	return out, nil
}

func (r *PostgresCatalogRepository) GetLocationByID(ctx context.Context, id uuid.UUID) (*domain.LocationRackSummary, error) {
	q := getQuerier(ctx, r.pool)
	row, err := q.GetLocationRackSummaryByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.NewNotFoundError("location", id.String())
		}
		return nil, fmt.Errorf("get location by id: %w", err)
	}

	summary := mapLocationSummary(
		row.ID, row.Code, row.Zone, row.Aisle, row.Rack, row.Bin,
		int(row.MaxCapacity), row.LocationType, int(row.CurrentOccupancy),
		int(row.ActiveBatchCount), int(row.HoldBatchCount),
		int(row.NearExpiryCount), int(row.ExpiredCount),
	)
	return &summary, nil
}

func (r *PostgresCatalogRepository) ListBatchesByLocationID(ctx context.Context, locationID uuid.UUID) ([]domain.BatchDetail, error) {
	q := getQuerier(ctx, r.pool)
	rows, err := q.ListBatchesByLocationID(ctx, locationID)
	if err != nil {
		return nil, fmt.Errorf("list batches by location: %w", err)
	}

	todayWIB := domain.TodayWIB(time.Now())
	out := make([]domain.BatchDetail, 0, len(rows))
	for _, row := range rows {
		var expiryStr *string
		var expiryTime *time.Time
		if row.ExpiryDate.Valid {
			t := row.ExpiryDate.Time
			formatted := t.Format("2006-01-02")
			expiryStr = &formatted
			expiryTime = &t
		}

		out = append(out, domain.BatchDetail{
			ID:           row.ID,
			LocationID:   row.LocationID,
			ProductID:    row.ProductID,
			SKU:          row.Sku,
			ProductName:  row.ProductName,
			BatchNo:      row.BatchNo,
			ExpiryDate:   expiryStr,
			Status:       domain.BatchStatus(row.Status),
			QtyOnHand:    int(row.QtyOnHand),
			QtyReserved:  int(row.QtyReserved),
			QtyAvailable: int(row.QtyAvailable),
			Version:      int(row.Version),
			ExpiryAlert:  domain.ComputeExpiryAlert(expiryTime, todayWIB),
			UpdatedAt:    row.UpdatedAt.Time.In(domain.WIBLocation()),
		})
	}
	return out, nil
}

func (r *PostgresCatalogRepository) ListProducts(ctx context.Context, filter domain.ProductFilter) ([]domain.ProductSummary, int64, error) {
	q := getQuerier(ctx, r.pool)
	var search pgtype.Text
	if filter.Search != nil {
		search = pgtype.Text{String: *filter.Search, Valid: true}
	}

	total, err := q.CountProducts(ctx, search)
	if err != nil {
		return nil, 0, fmt.Errorf("count products: %w", err)
	}

	rows, err := q.ListProducts(ctx, sqlcgen.ListProductsParams{
		Limit:  int32(filter.Pagination.Limit),
		Offset: int32(filter.Pagination.Offset()),
		Search: search,
	})
	if err != nil {
		return nil, 0, fmt.Errorf("list products: %w", err)
	}

	out := make([]domain.ProductSummary, 0, len(rows))
	for _, row := range rows {
		out = append(out, domain.ProductSummary{
			ID:                row.ID,
			SKU:               row.Sku,
			Barcode:           row.Barcode,
			Name:              row.Name,
			BaseUnit:          row.BaseUnit,
			MinStockThreshold: int(row.MinStockThreshold),
			TotalOnHand:       int(row.TotalOnHand),
			TotalReserved:     int(row.TotalReserved),
			TotalAvailable:    int(row.TotalAvailable),
		})
	}
	return out, total, nil
}

func (r *PostgresCatalogRepository) GetInventorySummary(ctx context.Context) (*domain.InventorySummary, error) {
	q := getQuerier(ctx, r.pool)
	row, err := q.GetInventorySummary(ctx)
	if err != nil {
		return nil, fmt.Errorf("get inventory summary: %w", err)
	}

	var utilPct float64
	if row.TotalCapacity > 0 {
		utilPct = math.Round((float64(row.TotalOccupancy)/float64(row.TotalCapacity))*10000) / 100
	}

	return &domain.InventorySummary{
		TotalLocations:     int(row.TotalLocations),
		TotalCapacity:      int(row.TotalCapacity),
		TotalOccupancy:     int(row.TotalOccupancy),
		UtilizationPct:     utilPct,
		ActiveBatches:      int(row.ActiveBatches),
		HoldBatches:        int(row.HoldBatches),
		TotalReservedUnits: int(row.TotalReservedUnits),
		NearExpiryBatches:  int(row.NearExpiryBatches),
		ExpiredBatches:     int(row.ExpiredBatches),
	}, nil
}

func (r *PostgresCatalogRepository) ListLedger(ctx context.Context, filter domain.LedgerFilter) ([]domain.StockLedgerEntry, int64, error) {
	q := getQuerier(ctx, r.pool)

	var prodID uuid.NullUUID
	if filter.ProductID != nil {
		prodID = uuid.NullUUID{UUID: *filter.ProductID, Valid: true}
	}
	var locID uuid.NullUUID
	if filter.LocationID != nil {
		locID = uuid.NullUUID{UUID: *filter.LocationID, Valid: true}
	}
	var moveType pgtype.Text
	if filter.MovementType != nil {
		moveType = pgtype.Text{String: string(*filter.MovementType), Valid: true}
	}

	total, err := q.CountStockLedger(ctx, sqlcgen.CountStockLedgerParams{
		ProductID:    prodID,
		LocationID:   locID,
		MovementType: moveType,
	})
	if err != nil {
		return nil, 0, fmt.Errorf("count stock ledger: %w", err)
	}

	rows, err := q.ListStockLedger(ctx, sqlcgen.ListStockLedgerParams{
		Limit:        int32(filter.Pagination.Limit),
		Offset:       int32(filter.Pagination.Offset()),
		ProductID:    prodID,
		LocationID:   locID,
		MovementType: moveType,
	})
	if err != nil {
		return nil, 0, fmt.Errorf("list stock ledger: %w", err)
	}

	out := make([]domain.StockLedgerEntry, 0, len(rows))
	for _, row := range rows {
		var refID *string
		if row.ReferenceID.Valid {
			s := row.ReferenceID.String
			refID = &s
		}
		var notes *string
		if row.Notes.Valid {
			s := row.Notes.String
			notes = &s
		}

		out = append(out, domain.StockLedgerEntry{
			ID:           row.ID,
			LocationID:   row.LocationID,
			LocationCode: row.LocationCode,
			ProductID:    row.ProductID,
			SKU:          row.Sku,
			ProductName:  row.ProductName,
			BatchID:      row.BatchID,
			BatchNo:      row.BatchNo,
			MovementType: domain.MovementType(row.MovementType),
			QtyChange:    int(row.QtyChange),
			QtyBefore:    int(row.QtyBefore),
			QtyAfter:     int(row.QtyAfter),
			ReferenceID:  refID,
			Notes:        notes,
			CreatedBy:    row.CreatedBy,
			CreatedAt:    row.CreatedAt.Time.In(domain.WIBLocation()),
		})
	}
	return out, total, nil
}

func mapLocationSummary(
	id uuid.UUID,
	code, zone, aisle, rack, bin string,
	maxCap int,
	locType string,
	occupancy, activeCount, holdCount, nearExpiryCount, expiredCount int,
) domain.LocationRackSummary {
	pct, alert := domain.ComputeCapacityAlert(occupancy, maxCap)
	avail := maxCap - occupancy
	if avail < 0 {
		avail = 0
	}
	return domain.LocationRackSummary{
		ID:                id,
		Code:              code,
		Zone:              zone,
		Aisle:             aisle,
		Rack:              rack,
		Bin:               bin,
		MaxCapacity:       maxCap,
		LocationType:      domain.LocationType(locType),
		CurrentOccupancy:  occupancy,
		AvailableCapacity: avail,
		OccupancyPct:      pct,
		CapacityAlert:     alert,
		ActiveBatchCount:  activeCount,
		HoldBatchCount:    holdCount,
		NearExpiryCount:   nearExpiryCount,
		ExpiredCount:      expiredCount,
	}
}
