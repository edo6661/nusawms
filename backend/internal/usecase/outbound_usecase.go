package usecase

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/nusawms/wms-backend/internal/domain"
)

type OutboundUsecase struct {
	txMgr   domain.TxManager
	repo    domain.OutboundRepository
	courier domain.CourierClient
	metrics domain.MetricsRecorder
}

func NewOutboundUsecase(
	txMgr domain.TxManager,
	repo domain.OutboundRepository,
	courier domain.CourierClient,
	metrics ...domain.MetricsRecorder,
) *OutboundUsecase {
	var m domain.MetricsRecorder
	if len(metrics) > 0 {
		m = metrics[0]
	}
	return &OutboundUsecase{
		txMgr:   txMgr,
		repo:    repo,
		courier: courier,
		metrics: m,
	}
}

func (u *OutboundUsecase) CreateOrder(ctx context.Context, cmd domain.CreateOutboundOrderCommand) (*domain.CreateOutboundOrderResult, error) {
	cmd.IdempotencyKey = trimOptionalString(cmd.IdempotencyKey)
	items, err := normalizeAndSortOutboundItems(cmd)
	if err != nil {
		return nil, err
	}

	if cmd.IdempotencyKey != nil {
		existingID, found, err := u.repo.GetOutboundOrderIDByIdempotencyKey(ctx, *cmd.IdempotencyKey)
		if err != nil {
			return nil, err
		}
		if found {
			return u.replayOrder(ctx, existingID, items)
		}
	}

	var createdOrderID uuid.UUID
	err = u.txMgr.WithinTransaction(ctx, func(txCtx context.Context) error {
		orderNo, err := generateOrderNo()
		if err != nil {
			return err
		}

		order, err := u.repo.InsertOutboundOrder(txCtx, orderNo, domain.OutboundOrderStatusPending, cmd.IdempotencyKey)
		if err != nil {
			return err
		}
		createdOrderID = order.ID

		for _, item := range items {
			prod, err := u.repo.GetProductBasicByID(txCtx, item.ProductID)
			if err != nil {
				return err
			}

			batches, err := u.repo.LockFEFOEligibleBatches(txCtx, prod.ID)
			if err != nil {
				return err
			}

			totalAvailable := 0
			for _, b := range batches {
				totalAvailable += b.QtyAvailable
			}
			if totalAvailable < item.QtyRequested {
				return domain.NewInsufficientStockError(prod.ID.String(), prod.SKU, item.QtyRequested, totalAvailable)
			}

			itemID, err := u.repo.InsertOutboundItem(txCtx, order.ID, prod.ID, item.QtyRequested, item.QtyRequested)
			if err != nil {
				return err
			}

			remaining := item.QtyRequested
			for _, b := range batches {
				if remaining == 0 {
					break
				}
				take := remaining
				if b.QtyAvailable < take {
					take = b.QtyAvailable
				}

				if err := u.repo.InsertOutboundAllocation(
					txCtx,
					itemID,
					b.ID,
					b.LocationID,
					take,
					domain.OutboundAllocationStatusReserved,
				); err != nil {
					return err
				}
				if u.metrics != nil {
					u.metrics.IncAllocation()
				}

				availBefore, err := u.repo.ReserveBatchStock(txCtx, b.ID, take)
				if err != nil {
					return err
				}

				if err := u.repo.InsertStockLedger(txCtx, domain.CreateLedgerEntryParams{
					LocationID:   b.LocationID,
					ProductID:    prod.ID,
					BatchID:      b.ID,
					MovementType: domain.MovementTypeReserve,
					QtyChange:    -take,
					QtyBefore:    availBefore,
					QtyAfter:     availBefore - take,
					ReferenceID:  &order.OrderNo,
					CreatedBy:    domain.DefaultDemoActor,
				}); err != nil {
					return err
				}

				remaining -= take
			}
		}

		return u.repo.UpdateOutboundOrderStatus(txCtx, order.ID, domain.OutboundOrderStatusAllocated, nil)
	})
	if err != nil {
		if errors.Is(err, domain.ErrIdempotencyKeyConflict) && cmd.IdempotencyKey != nil {
			existingID, found, lookupErr := u.repo.GetOutboundOrderIDByIdempotencyKey(ctx, *cmd.IdempotencyKey)
			if lookupErr != nil {
				return nil, lookupErr
			}
			if found {
				return u.replayOrder(ctx, existingID, items)
			}
		}
		return nil, err
	}

	detail, err := u.repo.GetOutboundOrderDetail(ctx, createdOrderID)
	if err != nil {
		return nil, err
	}
	return &domain.CreateOutboundOrderResult{
		Order:            detail,
		IdempotentReplay: false,
	}, nil
}

// a replay is only valid for the same items, otherwise the caller would mistake an old order for the new one
func (u *OutboundUsecase) replayOrder(ctx context.Context, orderID uuid.UUID, items []domain.CreateOutboundItemInput) (*domain.CreateOutboundOrderResult, error) {
	detail, err := u.repo.GetOutboundOrderDetail(ctx, orderID)
	if err != nil {
		return nil, err
	}
	ordered := make(map[uuid.UUID]int, len(detail.Items))
	for _, item := range detail.Items {
		ordered[item.ProductID] += item.QtyRequested
	}
	same := len(ordered) == len(items)
	for _, item := range items {
		same = same && ordered[item.ProductID] == item.QtyRequested
	}
	if !same {
		return nil, domain.NewIdempotencyKeyReusedError(detail.OrderNo)
	}
	return &domain.CreateOutboundOrderResult{Order: detail, IdempotentReplay: true}, nil
}

func (u *OutboundUsecase) ListOrders(ctx context.Context, filter domain.OutboundOrderFilter) ([]domain.OutboundOrderSummary, int64, error) {
	if filter.Page <= 0 {
		filter.Page = 1
	}
	if filter.Limit <= 0 {
		filter.Limit = 20
	}
	if filter.Limit > 100 {
		filter.Limit = 100
	}
	return u.repo.ListOutboundOrders(ctx, filter)
}

func (u *OutboundUsecase) GetOrder(ctx context.Context, orderID uuid.UUID) (*domain.OutboundOrderDetail, error) {
	return u.repo.GetOutboundOrderDetail(ctx, orderID)
}

func (u *OutboundUsecase) PickOrder(ctx context.Context, orderID uuid.UUID) (*domain.OutboundOrderDetail, error) {
	err := u.txMgr.WithinTransaction(ctx, func(txCtx context.Context) error {
		locked, err := u.repo.LockOutboundOrderForUpdate(txCtx, orderID)
		if err != nil {
			return err
		}
		if err := domain.ValidateOutboundTransition(locked.Status, domain.OutboundOrderStatusPicked); err != nil {
			return err
		}
		if err := u.repo.MarkOrderItemsAndAllocationsPicked(txCtx, orderID); err != nil {
			return err
		}
		return u.repo.UpdateOutboundOrderStatus(txCtx, orderID, domain.OutboundOrderStatusPicked, nil)
	})
	if err != nil {
		return nil, err
	}
	return u.repo.GetOutboundOrderDetail(ctx, orderID)
}

func (u *OutboundUsecase) DispatchOrder(ctx context.Context, orderID uuid.UUID) (*domain.OutboundOrderDetail, error) {
	detail, err := u.repo.GetOutboundOrderDetail(ctx, orderID)
	if err != nil {
		return nil, err
	}
	if err := domain.ValidateOutboundTransition(detail.Status, domain.OutboundOrderStatusDispatched); err != nil {
		return nil, err
	}

	// courier call is strictly outside WithinTransaction so external network latency never holds DB locks
	trackingNo, err := u.courier.CreateShipment(ctx, domain.OutboundOrderSummary{
		ID:             detail.ID,
		OrderNo:        detail.OrderNo,
		Status:         detail.Status,
		TrackingNumber: detail.TrackingNumber,
		ItemCount:      detail.ItemCount,
		TotalRequested: detail.TotalRequested,
		TotalAllocated: detail.TotalAllocated,
		TotalPicked:    detail.TotalPicked,
		CreatedAt:      detail.CreatedAt,
		UpdatedAt:      detail.UpdatedAt,
	})
	if err != nil {
		if _, ok := domain.AsAppError(err); ok {
			return nil, err
		}
		return nil, domain.NewCourierUnavailableError(domain.CircuitBreakerStateClosed, domain.CourierChaosModeError)
	}

	err = u.txMgr.WithinTransaction(ctx, func(txCtx context.Context) error {
		locked, err := u.repo.LockOutboundOrderForUpdate(txCtx, orderID)
		if err != nil {
			return err
		}
		if err := domain.ValidateOutboundTransition(locked.Status, domain.OutboundOrderStatusDispatched); err != nil {
			return err
		}

		targets, err := u.repo.ListOrderAllocationsAndLockBatches(txCtx, orderID)
		if err != nil {
			return err
		}

		for _, target := range targets {
			onHandBefore, err := u.repo.DispatchBatchStock(txCtx, target.BatchID, target.QtyAllocated)
			if err != nil {
				return err
			}
			if err := u.repo.InsertStockLedger(txCtx, domain.CreateLedgerEntryParams{
				LocationID:   target.LocationID,
				ProductID:    target.ProductID,
				BatchID:      target.BatchID,
				MovementType: domain.MovementTypeDispatch,
				QtyChange:    -target.QtyAllocated,
				QtyBefore:    onHandBefore,
				QtyAfter:     onHandBefore - target.QtyAllocated,
				ReferenceID:  &locked.OrderNo,
				CreatedBy:    domain.DefaultDemoActor,
			}); err != nil {
				return err
			}
		}

		if err := u.repo.UpdateOrderAllocationsStatus(txCtx, orderID, domain.OutboundAllocationStatusDispatched); err != nil {
			return err
		}
		if err := u.repo.UpdateOutboundOrderStatus(txCtx, orderID, domain.OutboundOrderStatusDispatched, &trackingNo); err != nil {
			return err
		}

		payload, err := json.Marshal(map[string]any{
			"order_id":        orderID.String(),
			"order_no":        locked.OrderNo,
			"tracking_number": trackingNo,
			"dispatched_at":   time.Now().In(domain.WIBLocation()).Format(time.RFC3339),
			"trace_id":        domain.TraceIDFromContext(txCtx),
		})
		if err != nil {
			return fmt.Errorf("marshal outbound dispatched payload: %w", err)
		}

		if _, err := u.repo.InsertOutboxEvent(
			txCtx,
			"OUTBOUND_ORDER",
			orderID,
			domain.OutboxEventTypeOutboundDispatched,
			payload,
		); err != nil {
			return err
		}

		return nil
	})
	if err != nil {
		return nil, err
	}

	return u.repo.GetOutboundOrderDetail(ctx, orderID)
}

func (u *OutboundUsecase) CancelOrder(ctx context.Context, orderID uuid.UUID) (*domain.OutboundOrderDetail, error) {
	err := u.txMgr.WithinTransaction(ctx, func(txCtx context.Context) error {
		locked, err := u.repo.LockOutboundOrderForUpdate(txCtx, orderID)
		if err != nil {
			return err
		}
		if err := domain.ValidateOutboundTransition(locked.Status, domain.OutboundOrderStatusCancelled); err != nil {
			return err
		}

		targets, err := u.repo.ListOrderAllocationsAndLockBatches(txCtx, orderID)
		if err != nil {
			return err
		}

		for _, target := range targets {
			availBefore, err := u.repo.ReleaseBatchStock(txCtx, target.BatchID, target.QtyAllocated)
			if err != nil {
				return err
			}
			if err := u.repo.InsertStockLedger(txCtx, domain.CreateLedgerEntryParams{
				LocationID:   target.LocationID,
				ProductID:    target.ProductID,
				BatchID:      target.BatchID,
				MovementType: domain.MovementTypeRelease,
				QtyChange:    target.QtyAllocated,
				QtyBefore:    availBefore,
				QtyAfter:     availBefore + target.QtyAllocated,
				ReferenceID:  &locked.OrderNo,
				CreatedBy:    domain.DefaultDemoActor,
			}); err != nil {
				return err
			}
		}

		if err := u.repo.UpdateOrderAllocationsStatus(txCtx, orderID, domain.OutboundAllocationStatusReleased); err != nil {
			return err
		}
		return u.repo.UpdateOutboundOrderStatus(txCtx, orderID, domain.OutboundOrderStatusCancelled, nil)
	})
	if err != nil {
		return nil, err
	}

	return u.repo.GetOutboundOrderDetail(ctx, orderID)
}

func normalizeAndSortOutboundItems(cmd domain.CreateOutboundOrderCommand) ([]domain.CreateOutboundItemInput, error) {
	fields := map[string]string{}

	if cmd.IdempotencyKey != nil && utf8.RuneCountInString(*cmd.IdempotencyKey) > 128 {
		fields["idempotency_key"] = "must not exceed 128 characters"
	}
	if len(cmd.Items) == 0 {
		fields["items"] = "must contain at least 1 item"
	}

	grouped := make(map[uuid.UUID]int, len(cmd.Items))
	for i, item := range cmd.Items {
		if item.ProductID == uuid.Nil {
			fields[fmt.Sprintf("items[%d].product_id", i)] = "is required"
		}
		if item.QtyRequested <= 0 {
			fields[fmt.Sprintf("items[%d].qty_requested", i)] = "must be greater than 0"
			continue
		}
		// checked before adding so repeated lines of one product cannot overflow the sum
		if item.QtyRequested > domain.MaxQuantity-grouped[item.ProductID] {
			fields[fmt.Sprintf("items[%d].qty_requested", i)] = domain.MaxQuantityMessage
			continue
		}
		if item.ProductID != uuid.Nil {
			grouped[item.ProductID] += item.QtyRequested
		}
	}

	if len(fields) > 0 {
		return nil, domain.NewValidationError("invalid outbound order payload", map[string]any{"fields": fields})
	}

	out := make([]domain.CreateOutboundItemInput, 0, len(grouped))
	for productID, qty := range grouped {
		out = append(out, domain.CreateOutboundItemInput{
			ProductID:    productID,
			QtyRequested: qty,
		})
	}

	// deterministic product_id ASC order prevents 40P01 deadlocks on concurrent multi-SKU orders
	sort.Slice(out, func(i, j int) bool {
		return out[i].ProductID.String() < out[j].ProductID.String()
	})
	return out, nil
}

func generateOrderNo() (string, error) {
	var b [3]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("generate order suffix: %w", err)
	}
	dateStr := domain.TodayWIB(time.Now()).Format("20060102")
	return fmt.Sprintf("OUT-%s-%s", dateStr, strings.ToUpper(hex.EncodeToString(b[:]))), nil
}
