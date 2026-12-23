package domain

import (
	"context"
	"time"

	"github.com/google/uuid"
)

type TxManager interface {
	WithinTransaction(ctx context.Context, fn func(ctx context.Context) error) error
}

type ReadinessChecker interface {
	CheckPostgres(ctx context.Context) error
	CheckRabbitMQ(ctx context.Context) error
}

type Pagination struct {
	Page  int
	Limit int
}

func (p Pagination) Offset() int {
	return (p.Page - 1) * p.Limit
}

type PageMeta struct {
	Page  int   `json:"page"`
	Limit int   `json:"limit"`
	Total int64 `json:"total"`
}

type LocationFilter struct {
	Zone         *string
	LocationType *LocationType
}

type ProductFilter struct {
	Search     *string
	Pagination Pagination
}

type LedgerFilter struct {
	ProductID    *uuid.UUID
	LocationID   *uuid.UUID
	MovementType *MovementType
	Pagination   Pagination
}

type LocationRackSummary struct {
	ID                uuid.UUID          `json:"id"`
	Code              string             `json:"code"`
	Zone              string             `json:"zone"`
	Aisle             string             `json:"aisle"`
	Rack              string             `json:"rack"`
	Bin               string             `json:"bin"`
	MaxCapacity       int                `json:"max_capacity"`
	LocationType      LocationType       `json:"location_type"`
	CurrentOccupancy  int                `json:"current_occupancy"`
	AvailableCapacity int                `json:"available_capacity"`
	OccupancyPct      float64            `json:"occupancy_pct"`
	CapacityAlert     CapacityAlertLevel `json:"capacity_alert"`
	ActiveBatchCount  int                `json:"active_batch_count"`
	HoldBatchCount    int                `json:"hold_batch_count"`
	NearExpiryCount   int                `json:"near_expiry_count"`
	ExpiredCount      int                `json:"expired_count"`
}

type BatchDetail struct {
	ID           uuid.UUID        `json:"id"`
	LocationID   uuid.UUID        `json:"location_id"`
	ProductID    uuid.UUID        `json:"product_id"`
	SKU          string           `json:"sku"`
	ProductName  string           `json:"product_name"`
	BatchNo      string           `json:"batch_no"`
	ExpiryDate   *string          `json:"expiry_date"`
	Status       BatchStatus      `json:"status"`
	QtyOnHand    int              `json:"qty_on_hand"`
	QtyReserved  int              `json:"qty_reserved"`
	QtyAvailable int              `json:"qty_available"`
	Version      int              `json:"version"`
	ExpiryAlert  ExpiryAlertLevel `json:"expiry_alert"`
	UpdatedAt    time.Time        `json:"updated_at"`
}

type LocationBatches struct {
	Location LocationRackSummary `json:"location"`
	Batches  []BatchDetail       `json:"batches"`
}

type ProductSummary struct {
	ID                uuid.UUID `json:"id"`
	SKU               string    `json:"sku"`
	Barcode           string    `json:"barcode"`
	Name              string    `json:"name"`
	BaseUnit          string    `json:"base_unit"`
	MinStockThreshold int       `json:"min_stock_threshold"`
	TotalOnHand       int       `json:"total_on_hand"`
	TotalReserved     int       `json:"total_reserved"`
	TotalAvailable    int       `json:"total_available"`
}

type InventorySummary struct {
	TotalLocations     int     `json:"total_locations"`
	TotalCapacity      int     `json:"total_capacity"`
	TotalOccupancy     int     `json:"total_occupancy"`
	UtilizationPct     float64 `json:"utilization_pct"`
	ActiveBatches      int     `json:"active_batches"`
	HoldBatches        int     `json:"hold_batches"`
	TotalReservedUnits int     `json:"total_reserved_units"`
	NearExpiryBatches  int     `json:"near_expiry_batches"`
	ExpiredBatches     int     `json:"expired_batches"`
}

type StockLedgerEntry struct {
	ID           uuid.UUID    `json:"id"`
	LocationID   uuid.UUID    `json:"location_id"`
	LocationCode string       `json:"location_code"`
	ProductID    uuid.UUID    `json:"product_id"`
	SKU          string       `json:"sku"`
	ProductName  string       `json:"product_name"`
	BatchID      uuid.UUID    `json:"batch_id"`
	BatchNo      string       `json:"batch_no"`
	MovementType MovementType `json:"movement_type"`
	QtyChange    int          `json:"qty_change"`
	QtyBefore    int          `json:"qty_before"`
	QtyAfter     int          `json:"qty_after"`
	ReferenceID  *string      `json:"reference_id"`
	Notes        *string      `json:"notes"`
	CreatedBy    string       `json:"created_by"`
	CreatedAt    time.Time    `json:"created_at"`
}

type CatalogRepository interface {
	ListLocations(ctx context.Context, filter LocationFilter) ([]LocationRackSummary, error)
	GetLocationByID(ctx context.Context, id uuid.UUID) (*LocationRackSummary, error)
	ListBatchesByLocationID(ctx context.Context, locationID uuid.UUID) ([]BatchDetail, error)
	ListProducts(ctx context.Context, filter ProductFilter) ([]ProductSummary, int64, error)
	GetInventorySummary(ctx context.Context) (*InventorySummary, error)
	ListLedger(ctx context.Context, filter LedgerFilter) ([]StockLedgerEntry, int64, error)
}
