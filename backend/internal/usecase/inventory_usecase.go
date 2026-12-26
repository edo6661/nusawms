package usecase

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/nusawms/wms-backend/internal/domain"
)

type InventoryUsecase struct {
	txMgr domain.TxManager
	repo  domain.InventoryRepository
}

func NewInventoryUsecase(txMgr domain.TxManager, repo domain.InventoryRepository) *InventoryUsecase {
	return &InventoryUsecase{
		txMgr: txMgr,
		repo:  repo,
	}
}

func (u *InventoryUsecase) ReceivePutaway(ctx context.Context, cmd domain.ReceivePutawayCommand) (*domain.ReceivePutawayResult, error) {
	cmd.BatchNo = strings.TrimSpace(cmd.BatchNo)
	cmd.ReferenceID = trimOptionalString(cmd.ReferenceID)
	cmd.Notes = trimOptionalString(cmd.Notes)

	if err := validateReceivePutaway(cmd); err != nil {
		return nil, err
	}

	var result *domain.ReceivePutawayResult
	err := u.txMgr.WithinTransaction(ctx, func(txCtx context.Context) error {
		// lock location row first so concurrent putaways into the same bin serialize capacity checks
		loc, err := u.repo.LockLocationByID(txCtx, cmd.LocationID)
		if err != nil {
			return err
		}

		prod, err := u.repo.GetProductBasicByID(txCtx, cmd.ProductID)
		if err != nil {
			return err
		}

		occupancy, err := u.repo.GetLocationOccupancy(txCtx, loc.ID)
		if err != nil {
			return err
		}

		if occupancy+cmd.Qty > loc.MaxCapacity {
			return domain.NewLocationCapacityExceededError(loc.Code, loc.MaxCapacity, occupancy, cmd.Qty)
		}

		existing, err := u.repo.GetBatchByNaturalKeyForUpdate(txCtx, loc.ID, prod.ID, cmd.BatchNo, domain.BatchStatusAvailable)
		if err != nil {
			return err
		}

		var batch *domain.BatchDetail
		var qtyBefore int
		if existing == nil {
			batch, err = u.repo.InsertInventoryBatch(txCtx, loc.ID, prod.ID, cmd.BatchNo, cmd.ExpiryDate, domain.BatchStatusAvailable, cmd.Qty)
			if err != nil {
				return err
			}
			qtyBefore = 0
		} else {
			if !sameExpiryDate(existing.ExpiryDate, cmd.ExpiryDate) {
				return domain.NewValidationError("expiry_date does not match existing batch", map[string]any{
					"fields": map[string]string{"expiry_date": "must match existing batch expiry_date"},
					"reason": "expiry_date_mismatch",
				})
			}
			qtyBefore = existing.QtyOnHand
			batch, err = u.repo.IncrementBatchQtyOnHand(txCtx, existing.ID, cmd.Qty)
			if err != nil {
				return err
			}
		}

		batch.SKU = prod.SKU
		batch.ProductName = prod.Name

		refID := cmd.ReferenceID
		if refID == nil {
			generated := generateReferenceID("RCV")
			refID = &generated
		}

		if err := u.repo.InsertStockLedger(txCtx, domain.CreateLedgerEntryParams{
			LocationID:   loc.ID,
			ProductID:    prod.ID,
			BatchID:      batch.ID,
			MovementType: domain.MovementTypeReceivePutaway,
			QtyChange:    cmd.Qty,
			QtyBefore:    qtyBefore,
			QtyAfter:     batch.QtyOnHand,
			ReferenceID:  refID,
			Notes:        cmd.Notes,
			CreatedBy:    domain.DefaultDemoActor,
		}); err != nil {
			return err
		}

		result = &domain.ReceivePutawayResult{
			Batch:             *batch,
			LocationOccupancy: occupancy + cmd.Qty,
			MaxCapacity:       loc.MaxCapacity,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (u *InventoryUsecase) Opname(ctx context.Context, cmd domain.OpnameCommand) (*domain.OpnameResult, error) {
	cmd.Notes = trimOptionalString(cmd.Notes)

	if err := validateOpname(cmd); err != nil {
		return nil, err
	}

	var result *domain.OpnameResult
	err := u.txMgr.WithinTransaction(ctx, func(txCtx context.Context) error {
		batch, err := u.repo.GetBatchDetailByID(txCtx, cmd.BatchID)
		if err != nil {
			return err
		}

		if batch.Version != cmd.Version {
			return domain.NewOptimisticLockConflictError(batch.ID.String(), cmd.Version, batch.Version)
		}
		if cmd.QtyOnHand < batch.QtyReserved {
			return domain.NewQtyBelowReservedError(batch.ID.String(), cmd.QtyOnHand, batch.QtyReserved)
		}

		if cmd.QtyOnHand > batch.QtyOnHand {
			// serialize upward adjustments against the location row to prevent capacity overflow
			loc, err := u.repo.LockLocationByID(txCtx, batch.LocationID)
			if err != nil {
				return err
			}

			batch, err = u.repo.GetBatchDetailByID(txCtx, cmd.BatchID)
			if err != nil {
				return err
			}
			if batch.Version != cmd.Version {
				return domain.NewOptimisticLockConflictError(batch.ID.String(), cmd.Version, batch.Version)
			}
			if cmd.QtyOnHand < batch.QtyReserved {
				return domain.NewQtyBelowReservedError(batch.ID.String(), cmd.QtyOnHand, batch.QtyReserved)
			}

			delta := cmd.QtyOnHand - batch.QtyOnHand
			if delta > 0 {
				occupancy, err := u.repo.GetLocationOccupancy(txCtx, loc.ID)
				if err != nil {
					return err
				}
				if occupancy+delta > loc.MaxCapacity {
					return domain.NewLocationCapacityExceededError(loc.Code, loc.MaxCapacity, occupancy, delta)
				}
			}
		}

		updated, ok, err := u.repo.UpdateBatchQtyOptimistic(txCtx, batch.ID, cmd.QtyOnHand, cmd.Version)
		if err != nil {
			return err
		}
		if !ok {
			latest, fetchErr := u.repo.GetBatchDetailByID(txCtx, cmd.BatchID)
			if fetchErr != nil {
				return fetchErr
			}
			if latest.Version != cmd.Version {
				return domain.NewOptimisticLockConflictError(batch.ID.String(), cmd.Version, latest.Version)
			}
			if cmd.QtyOnHand < latest.QtyReserved {
				return domain.NewQtyBelowReservedError(batch.ID.String(), cmd.QtyOnHand, latest.QtyReserved)
			}
			return domain.NewOptimisticLockConflictError(batch.ID.String(), cmd.Version, latest.Version)
		}

		updated.SKU = batch.SKU
		updated.ProductName = batch.ProductName
		qtyChange := updated.QtyOnHand - batch.QtyOnHand
		refID := generateReferenceID("OPN")

		if err := u.repo.InsertStockLedger(txCtx, domain.CreateLedgerEntryParams{
			LocationID:   updated.LocationID,
			ProductID:    updated.ProductID,
			BatchID:      updated.ID,
			MovementType: domain.MovementTypeOpnameAdj,
			QtyChange:    qtyChange,
			QtyBefore:    batch.QtyOnHand,
			QtyAfter:     updated.QtyOnHand,
			ReferenceID:  &refID,
			Notes:        cmd.Notes,
			CreatedBy:    domain.DefaultDemoActor,
		}); err != nil {
			return err
		}

		result = &domain.OpnameResult{
			Batch:     *updated,
			QtyChange: qtyChange,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (u *InventoryUsecase) UpdateBatchStatus(ctx context.Context, cmd domain.UpdateBatchStatusCommand) (*domain.UpdateBatchStatusResult, error) {
	cmd.Notes = trimOptionalString(cmd.Notes)

	if err := validateUpdateBatchStatus(cmd); err != nil {
		return nil, err
	}

	var result *domain.UpdateBatchStatusResult
	err := u.txMgr.WithinTransaction(ctx, func(txCtx context.Context) error {
		batch, err := u.repo.GetBatchDetailByIDForUpdate(txCtx, cmd.BatchID)
		if err != nil {
			return err
		}

		if batch.Status == cmd.Status {
			return domain.NewInvalidStateTransitionError("batch", string(batch.Status), string(cmd.Status), "batch is already in target status").
				WithReasonCode("ALREADY_IN_STATUS")
		}
		if cmd.Status == domain.BatchStatusHold && batch.QtyReserved > 0 {
			return domain.NewInvalidStateTransitionError("batch", string(batch.Status), string(cmd.Status), "cannot hold batch with active reservations").
				WithReasonCode("ACTIVE_RESERVATIONS")
		}

		siblingExists, err := u.repo.ExistsSiblingBatch(txCtx, batch.LocationID, batch.ProductID, batch.BatchNo, cmd.Status, batch.ID)
		if err != nil {
			return err
		}
		if siblingExists {
			return domain.NewInvalidStateTransitionError("batch", string(batch.Status), string(cmd.Status), "sibling batch with target status already exists").
				WithReasonCode("SIBLING_BATCH_EXISTS")
		}

		updated, err := u.repo.UpdateBatchStatus(txCtx, batch.ID, batch.Status, cmd.Status)
		if err != nil {
			return err
		}

		updated.SKU = batch.SKU
		updated.ProductName = batch.ProductName

		noteText := fmt.Sprintf("%s->%s", batch.Status, cmd.Status)
		if cmd.Notes != nil {
			noteText = noteText + ": " + *cmd.Notes
		}
		refID := generateReferenceID("HOLD")

		if err := u.repo.InsertStockLedger(txCtx, domain.CreateLedgerEntryParams{
			LocationID:   updated.LocationID,
			ProductID:    updated.ProductID,
			BatchID:      updated.ID,
			MovementType: domain.MovementTypeStatusChange,
			QtyChange:    0,
			QtyBefore:    updated.QtyOnHand,
			QtyAfter:     updated.QtyOnHand,
			ReferenceID:  &refID,
			Notes:        &noteText,
			CreatedBy:    domain.DefaultDemoActor,
		}); err != nil {
			return err
		}

		result = &domain.UpdateBatchStatusResult{
			Batch: *updated,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func validateReceivePutaway(cmd domain.ReceivePutawayCommand) error {
	fields := map[string]string{}
	if cmd.LocationID == uuid.Nil {
		fields["location_id"] = "is required"
	}
	if cmd.ProductID == uuid.Nil {
		fields["product_id"] = "is required"
	}
	if cmd.BatchNo == "" {
		fields["batch_no"] = "is required"
	} else if utf8.RuneCountInString(cmd.BatchNo) > 64 {
		fields["batch_no"] = "must be at most 64 characters"
	}
	if cmd.Qty <= 0 {
		fields["qty"] = "must be greater than 0"
	} else if cmd.Qty > domain.MaxQuantity {
		fields["qty"] = domain.MaxQuantityMessage
	}
	if cmd.ReferenceID != nil && utf8.RuneCountInString(*cmd.ReferenceID) > 128 {
		fields["reference_id"] = "must be at most 128 characters"
	}
	if cmd.Notes != nil && utf8.RuneCountInString(*cmd.Notes) > 255 {
		fields["notes"] = "must be at most 255 characters"
	}
	if len(fields) > 0 {
		return domain.NewValidationError("invalid receive-putaway payload", map[string]any{"fields": fields})
	}
	return nil
}

func validateOpname(cmd domain.OpnameCommand) error {
	fields := map[string]string{}
	if cmd.BatchID == uuid.Nil {
		fields["id"] = "is required"
	}
	if cmd.QtyOnHand < 0 {
		fields["qty_on_hand"] = "must be >= 0"
	} else if cmd.QtyOnHand > domain.MaxQuantity {
		fields["qty_on_hand"] = domain.MaxQuantityMessage
	}
	if cmd.Version < 1 {
		fields["version"] = "must be >= 1"
	}
	if cmd.Notes != nil && utf8.RuneCountInString(*cmd.Notes) > 255 {
		fields["notes"] = "must be at most 255 characters"
	}
	if len(fields) > 0 {
		return domain.NewValidationError("invalid opname payload", map[string]any{"fields": fields})
	}
	return nil
}

func validateUpdateBatchStatus(cmd domain.UpdateBatchStatusCommand) error {
	fields := map[string]string{}
	if cmd.BatchID == uuid.Nil {
		fields["id"] = "is required"
	}
	if !cmd.Status.IsValid() {
		fields["status"] = "must be AVAILABLE or HOLD"
	}
	if cmd.Notes != nil && utf8.RuneCountInString(*cmd.Notes) > 220 {
		fields["notes"] = "must be at most 220 characters"
	}
	if len(fields) > 0 {
		return domain.NewValidationError("invalid batch status payload", map[string]any{"fields": fields})
	}
	return nil
}

func trimOptionalString(v *string) *string {
	if v == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*v)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

func sameExpiryDate(existing *string, incoming *time.Time) bool {
	if existing == nil && incoming == nil {
		return true
	}
	if existing == nil || incoming == nil {
		return false
	}
	return *existing == incoming.Format("2006-01-02")
}

func generateReferenceID(prefix string) string {
	var b [3]byte
	_, _ = rand.Read(b[:])
	datePart := domain.TodayWIB(time.Now()).Format("20060102")
	return fmt.Sprintf("%s-%s-%s", prefix, datePart, strings.ToUpper(hex.EncodeToString(b[:])))
}
