package domain

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// quantities are int32 in the database, the cap keeps sums far away from overflow
const (
	MaxQuantity        = 1_000_000
	MaxQuantityMessage = "must not exceed 1000000"
)

type LocationCapacity struct {
	ID          uuid.UUID
	Code        string
	MaxCapacity int
}

type ProductBasic struct {
	ID   uuid.UUID
	SKU  string
	Name string
}

type ReceivePutawayCommand struct {
	LocationID  uuid.UUID
	ProductID   uuid.UUID
	BatchNo     string
	ExpiryDate  *time.Time
	Qty         int
	ReferenceID *string
	Notes       *string
}

type ReceivePutawayResult struct {
	Batch             BatchDetail `json:"batch"`
	LocationOccupancy int         `json:"location_occupancy"`
	MaxCapacity       int         `json:"max_capacity"`
}

type OpnameCommand struct {
	BatchID   uuid.UUID
	QtyOnHand int
	Version   int
	Notes     *string
}

type OpnameResult struct {
	Batch     BatchDetail `json:"batch"`
	QtyChange int         `json:"qty_change"`
}

type UpdateBatchStatusCommand struct {
	BatchID uuid.UUID
	Status  BatchStatus
	Notes   *string
}

type UpdateBatchStatusResult struct {
	Batch BatchDetail `json:"batch"`
}

type CreateLedgerEntryParams struct {
	LocationID   uuid.UUID
	ProductID    uuid.UUID
	BatchID      uuid.UUID
	MovementType MovementType
	QtyChange    int
	QtyBefore    int
	QtyAfter     int
	ReferenceID  *string
	Notes        *string
	CreatedBy    string
}

type InventoryRepository interface {
	LockLocationByID(ctx context.Context, id uuid.UUID) (*LocationCapacity, error)
	GetProductBasicByID(ctx context.Context, id uuid.UUID) (*ProductBasic, error)
	GetLocationOccupancy(ctx context.Context, locationID uuid.UUID) (int, error)
	GetBatchByNaturalKeyForUpdate(ctx context.Context, locationID, productID uuid.UUID, batchNo string, status BatchStatus) (*BatchDetail, error)
	InsertInventoryBatch(ctx context.Context, locationID, productID uuid.UUID, batchNo string, expiryDate *time.Time, status BatchStatus, qtyOnHand int) (*BatchDetail, error)
	IncrementBatchQtyOnHand(ctx context.Context, batchID uuid.UUID, delta int) (*BatchDetail, error)
	GetBatchDetailByID(ctx context.Context, batchID uuid.UUID) (*BatchDetail, error)
	GetBatchDetailByIDForUpdate(ctx context.Context, batchID uuid.UUID) (*BatchDetail, error)
	UpdateBatchQtyOptimistic(ctx context.Context, batchID uuid.UUID, qtyOnHand int, expectedVersion int) (*BatchDetail, bool, error)
	ExistsSiblingBatch(ctx context.Context, locationID, productID uuid.UUID, batchNo string, status BatchStatus, excludeID uuid.UUID) (bool, error)
	UpdateBatchStatus(ctx context.Context, batchID uuid.UUID, currentStatus, targetStatus BatchStatus) (*BatchDetail, error)
	InsertStockLedger(ctx context.Context, params CreateLedgerEntryParams) error
}
