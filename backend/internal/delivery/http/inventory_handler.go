package httpdelivery

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/nusawms/wms-backend/internal/domain"
	"github.com/nusawms/wms-backend/internal/usecase"
)

const maxRequestBodyBytes = 1 << 20

type InventoryHandler struct {
	uc     *usecase.InventoryUsecase
	logger *slog.Logger
}

func NewInventoryHandler(uc *usecase.InventoryUsecase, logger *slog.Logger) *InventoryHandler {
	return &InventoryHandler{uc: uc, logger: logger}
}

type receivePutawayRequest struct {
	LocationID  string  `json:"location_id"`
	ProductID   string  `json:"product_id"`
	BatchNo     string  `json:"batch_no"`
	ExpiryDate  *string `json:"expiry_date"`
	Qty         *int    `json:"qty"`
	ReferenceID *string `json:"reference_id"`
	Notes       *string `json:"notes"`
}

type opnameRequest struct {
	QtyOnHand *int    `json:"qty_on_hand"`
	Version   *int    `json:"version"`
	Notes     *string `json:"notes"`
}

type updateBatchStatusRequest struct {
	Status string  `json:"status"`
	Notes  *string `json:"notes"`
}

func (h *InventoryHandler) ReceivePutaway(w http.ResponseWriter, r *http.Request) {
	var req receivePutawayRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		WriteError(w, r, h.logger, err)
		return
	}

	fields := map[string]string{}

	locID, err := uuid.Parse(strings.TrimSpace(req.LocationID))
	if err != nil {
		fields["location_id"] = "must be a valid UUID"
	}

	prodID, err := uuid.Parse(strings.TrimSpace(req.ProductID))
	if err != nil {
		fields["product_id"] = "must be a valid UUID"
	}

	var expiryDate *time.Time
	if req.ExpiryDate != nil {
		trimmed := strings.TrimSpace(*req.ExpiryDate)
		if trimmed != "" {
			parsed, parseErr := time.Parse("2006-01-02", trimmed)
			if parseErr != nil {
				fields["expiry_date"] = "must be formatted as YYYY-MM-DD"
			} else {
				expiryDate = &parsed
			}
		}
	}

	qty := 0
	if req.Qty == nil {
		fields["qty"] = "is required"
	} else {
		qty = *req.Qty
		if qty <= 0 {
			fields["qty"] = "must be greater than 0"
		}
	}

	if len(fields) > 0 {
		WriteError(w, r, h.logger, domain.NewValidationError("invalid receive-putaway payload", map[string]any{"fields": fields}))
		return
	}

	res, err := h.uc.ReceivePutaway(r.Context(), domain.ReceivePutawayCommand{
		LocationID:  locID,
		ProductID:   prodID,
		BatchNo:     req.BatchNo,
		ExpiryDate:  expiryDate,
		Qty:         qty,
		ReferenceID: req.ReferenceID,
		Notes:       req.Notes,
	})
	if err != nil {
		WriteError(w, r, h.logger, err)
		return
	}

	WriteJSON(w, r, http.StatusCreated, res)
}

func (h *InventoryHandler) Opname(w http.ResponseWriter, r *http.Request) {
	batchID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		WriteError(w, r, h.logger, domain.NewValidationError("invalid batch id", map[string]any{
			"fields": map[string]string{"id": "must be a valid UUID"},
		}))
		return
	}

	var req opnameRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		WriteError(w, r, h.logger, err)
		return
	}

	fields := map[string]string{}
	if req.QtyOnHand == nil {
		fields["qty_on_hand"] = "is required"
	} else if *req.QtyOnHand < 0 {
		fields["qty_on_hand"] = "must be >= 0"
	}
	if req.Version == nil {
		fields["version"] = "is required"
	} else if *req.Version < 1 {
		fields["version"] = "must be >= 1"
	}
	if len(fields) > 0 {
		WriteError(w, r, h.logger, domain.NewValidationError("invalid opname payload", map[string]any{"fields": fields}))
		return
	}

	res, err := h.uc.Opname(r.Context(), domain.OpnameCommand{
		BatchID:   batchID,
		QtyOnHand: *req.QtyOnHand,
		Version:   *req.Version,
		Notes:     req.Notes,
	})
	if err != nil {
		WriteError(w, r, h.logger, err)
		return
	}

	WriteJSON(w, r, http.StatusOK, res)
}

func (h *InventoryHandler) UpdateBatchStatus(w http.ResponseWriter, r *http.Request) {
	batchID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		WriteError(w, r, h.logger, domain.NewValidationError("invalid batch id", map[string]any{
			"fields": map[string]string{"id": "must be a valid UUID"},
		}))
		return
	}

	var req updateBatchStatusRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		WriteError(w, r, h.logger, err)
		return
	}

	targetStatus := domain.BatchStatus(strings.TrimSpace(req.Status))
	if !targetStatus.IsValid() {
		WriteError(w, r, h.logger, domain.NewValidationError("invalid batch status", map[string]any{
			"fields": map[string]string{"status": "must be AVAILABLE or HOLD"},
		}))
		return
	}

	res, err := h.uc.UpdateBatchStatus(r.Context(), domain.UpdateBatchStatusCommand{
		BatchID: batchID,
		Status:  targetStatus,
		Notes:   req.Notes,
	})
	if err != nil {
		WriteError(w, r, h.logger, err)
		return
	}

	WriteJSON(w, r, http.StatusOK, res)
}

func decodeJSONBody(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBodyBytes)
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		return domain.NewValidationError("invalid JSON request body", map[string]any{"reason": err.Error()})
	}
	if hasNULString(raw) {
		return domain.NewValidationError("invalid JSON request body", map[string]any{"reason": "text must not contain NUL characters"})
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()

	if err := dec.Decode(dst); err != nil {
		return domain.NewValidationError("invalid JSON request body", map[string]any{"reason": err.Error()})
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return domain.NewValidationError("request body must contain a single JSON object", map[string]any{"reason": "trailing_json_data"})
	}
	return nil
}

// postgres text cannot store NUL, so it is refused here instead of surfacing as a 500
func hasNULString(raw []byte) bool {
	dec := json.NewDecoder(bytes.NewReader(raw))
	for {
		tok, err := dec.Token()
		if err != nil {
			return false
		}
		if s, ok := tok.(string); ok && strings.ContainsRune(s, 0) {
			return true
		}
	}
}
