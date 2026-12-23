package domain

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
)

var ErrIdempotencyKeyConflict = errors.New("outbound idempotency key conflict")

func CanTransitionOutboundOrder(from, to OutboundOrderStatus) bool {
	switch from {
	case OutboundOrderStatusPending:
		return to == OutboundOrderStatusAllocated || to == OutboundOrderStatusCancelled
	case OutboundOrderStatusAllocated:
		return to == OutboundOrderStatusPicked || to == OutboundOrderStatusCancelled
	case OutboundOrderStatusPicked:
		return to == OutboundOrderStatusDispatched || to == OutboundOrderStatusCancelled
	case OutboundOrderStatusDispatched, OutboundOrderStatusCancelled:
		return false
	default:
		return false
	}
}

func ValidateOutboundTransition(from, to OutboundOrderStatus) error {
	if !CanTransitionOutboundOrder(from, to) {
		return NewInvalidStateTransitionError("outbound_order", string(from), string(to), "")
	}
	return nil
}

type OutboundOrderFilter struct {
	Status *OutboundOrderStatus
	Page   int
	Limit  int
}

type OutboundOrderSummary struct {
	ID             uuid.UUID           `json:"id"`
	OrderNo        string              `json:"order_no"`
	Status         OutboundOrderStatus `json:"status"`
	TrackingNumber *string             `json:"tracking_number"`
	ItemCount      int                 `json:"item_count"`
	TotalRequested int                 `json:"total_requested"`
	TotalAllocated int                 `json:"total_allocated"`
	TotalPicked    int                 `json:"total_picked"`
	CreatedAt      time.Time           `json:"created_at"`
	UpdatedAt      time.Time           `json:"updated_at"`
}

type OutboundAllocationDetail struct {
	ID           uuid.UUID                `json:"id"`
	BatchID      uuid.UUID                `json:"batch_id"`
	BatchNo      string                   `json:"batch_no"`
	ExpiryDate   *string                  `json:"expiry_date"`
	LocationID   uuid.UUID                `json:"location_id"`
	LocationCode string                   `json:"location_code"`
	Zone         string                   `json:"zone"`
	Aisle        string                   `json:"aisle"`
	Rack         string                   `json:"rack"`
	Bin          string                   `json:"bin"`
	QtyAllocated int                      `json:"qty_allocated"`
	QtyPicked    int                      `json:"qty_picked"`
	Status       OutboundAllocationStatus `json:"status"`
}

type OutboundItemDetail struct {
	ID           uuid.UUID                  `json:"id"`
	ProductID    uuid.UUID                  `json:"product_id"`
	SKU          string                     `json:"sku"`
	ProductName  string                     `json:"product_name"`
	QtyRequested int                        `json:"qty_requested"`
	QtyAllocated int                        `json:"qty_allocated"`
	QtyPicked    int                        `json:"qty_picked"`
	Allocations  []OutboundAllocationDetail `json:"allocations"`
}

type OutboundOrderDetail struct {
	ID             uuid.UUID            `json:"id"`
	OrderNo        string               `json:"order_no"`
	Status         OutboundOrderStatus  `json:"status"`
	TrackingNumber *string              `json:"tracking_number"`
	IdempotencyKey *string              `json:"idempotency_key"`
	ItemCount      int                  `json:"item_count"`
	TotalRequested int                  `json:"total_requested"`
	TotalAllocated int                  `json:"total_allocated"`
	TotalPicked    int                  `json:"total_picked"`
	CreatedAt      time.Time            `json:"created_at"`
	UpdatedAt      time.Time            `json:"updated_at"`
	Items          []OutboundItemDetail `json:"items"`
}

type CreateOutboundItemInput struct {
	ProductID    uuid.UUID
	QtyRequested int
}

type CreateOutboundOrderCommand struct {
	IdempotencyKey *string
	Items          []CreateOutboundItemInput
}

type CreateOutboundOrderResult struct {
	Order            *OutboundOrderDetail
	IdempotentReplay bool
}

type FEFOEligibleBatch struct {
	ID           uuid.UUID
	LocationID   uuid.UUID
	ProductID    uuid.UUID
	BatchNo      string
	ExpiryDate   *time.Time
	QtyOnHand    int
	QtyReserved  int
	QtyAvailable int
}

type AllocationMutationTarget struct {
	AllocationID uuid.UUID
	BatchID      uuid.UUID
	LocationID   uuid.UUID
	ProductID    uuid.UUID
	QtyAllocated int
}

type CourierClient interface {
	CreateShipment(ctx context.Context, order OutboundOrderSummary) (string, error)
}

type OutboundRepository interface {
	GetProductBasicByID(ctx context.Context, id uuid.UUID) (*ProductBasic, error)
	GetOutboundOrderIDByIdempotencyKey(ctx context.Context, key string) (uuid.UUID, bool, error)
	InsertOutboundOrder(ctx context.Context, orderNo string, status OutboundOrderStatus, idempotencyKey *string) (*OutboundOrderSummary, error)
	LockOutboundOrderForUpdate(ctx context.Context, orderID uuid.UUID) (*OutboundOrderSummary, error)
	UpdateOutboundOrderStatus(ctx context.Context, orderID uuid.UUID, status OutboundOrderStatus, trackingNumber *string) error
	ListOutboundOrders(ctx context.Context, filter OutboundOrderFilter) ([]OutboundOrderSummary, int64, error)
	GetOutboundOrderDetail(ctx context.Context, orderID uuid.UUID) (*OutboundOrderDetail, error)
	LockFEFOEligibleBatches(ctx context.Context, productID uuid.UUID) ([]FEFOEligibleBatch, error)
	InsertOutboundItem(ctx context.Context, orderID, productID uuid.UUID, qtyRequested, qtyAllocated int) (uuid.UUID, error)
	InsertOutboundAllocation(ctx context.Context, itemID, batchID, locationID uuid.UUID, qtyAllocated int, status OutboundAllocationStatus) error
	ReserveBatchStock(ctx context.Context, batchID uuid.UUID, qty int) (int, error)
	MarkOrderItemsAndAllocationsPicked(ctx context.Context, orderID uuid.UUID) error
	ListOrderAllocationsAndLockBatches(ctx context.Context, orderID uuid.UUID) ([]AllocationMutationTarget, error)
	DispatchBatchStock(ctx context.Context, batchID uuid.UUID, qty int) (int, error)
	ReleaseBatchStock(ctx context.Context, batchID uuid.UUID, qty int) (int, error)
	UpdateOrderAllocationsStatus(ctx context.Context, orderID uuid.UUID, status OutboundAllocationStatus) error
	InsertOutboxEvent(ctx context.Context, aggregateType string, aggregateID uuid.UUID, eventType OutboxEventType, payload []byte) (uuid.UUID, error)
	InsertStockLedger(ctx context.Context, params CreateLedgerEntryParams) error
}
