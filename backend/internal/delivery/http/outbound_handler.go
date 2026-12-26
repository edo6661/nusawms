package httpdelivery

import (
	"context"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/nusawms/wms-backend/internal/domain"
	"github.com/nusawms/wms-backend/internal/usecase"
)

type OutboundHandler struct {
	uc     *usecase.OutboundUsecase
	logger *slog.Logger
}

func NewOutboundHandler(uc *usecase.OutboundUsecase, logger *slog.Logger) *OutboundHandler {
	return &OutboundHandler{uc: uc, logger: logger}
}

type createOutboundItemRequest struct {
	ProductID    string `json:"product_id"`
	QtyRequested *int   `json:"qty_requested"`
}

type createOutboundOrderRequest struct {
	Items []createOutboundItemRequest `json:"items"`
}

func (h *OutboundHandler) CreateOrder(w http.ResponseWriter, r *http.Request) {
	var req createOutboundOrderRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		WriteError(w, r, h.logger, err)
		return
	}

	fields := map[string]string{}

	var idempotencyKey *string
	if rawKey := strings.TrimSpace(r.Header.Get("Idempotency-Key")); rawKey != "" {
		if utf8.RuneCountInString(rawKey) > 128 {
			fields["idempotency_key"] = "must not exceed 128 characters"
		} else if !utf8.ValidString(rawKey) {
			fields["idempotency_key"] = "must be valid UTF-8"
		} else {
			idempotencyKey = &rawKey
		}
	}

	if len(req.Items) == 0 {
		fields["items"] = "must contain at least 1 item"
	}

	items := make([]domain.CreateOutboundItemInput, 0, len(req.Items))
	for i, item := range req.Items {
		idx := strconv.Itoa(i)
		prodID, err := uuid.Parse(strings.TrimSpace(item.ProductID))
		if err != nil {
			fields["items["+idx+"].product_id"] = "must be a valid UUID"
		}

		qty := 0
		if item.QtyRequested == nil {
			fields["items["+idx+"].qty_requested"] = "is required"
		} else {
			qty = *item.QtyRequested
			if qty <= 0 {
				fields["items["+idx+"].qty_requested"] = "must be greater than 0"
			}
		}

		if err == nil && qty > 0 {
			items = append(items, domain.CreateOutboundItemInput{
				ProductID:    prodID,
				QtyRequested: qty,
			})
		}
	}

	if len(fields) > 0 {
		WriteError(w, r, h.logger, domain.NewValidationError("invalid outbound order payload", map[string]any{"fields": fields}))
		return
	}

	res, err := h.uc.CreateOrder(r.Context(), domain.CreateOutboundOrderCommand{
		IdempotencyKey: idempotencyKey,
		Items:          items,
	})
	if err != nil {
		WriteError(w, r, h.logger, err)
		return
	}

	status := http.StatusCreated
	if res.IdempotentReplay {
		status = http.StatusOK
	}
	WriteJSON(w, r, status, res.Order)
}

func (h *OutboundHandler) ListOrders(w http.ResponseWriter, r *http.Request) {
	pag, err := parsePagination(r)
	if err != nil {
		WriteError(w, r, h.logger, err)
		return
	}

	var statusPtr *domain.OutboundOrderStatus
	if rawStatus := strings.TrimSpace(r.URL.Query().Get("status")); rawStatus != "" {
		st := domain.OutboundOrderStatus(rawStatus)
		if !st.IsValid() {
			WriteError(w, r, h.logger, domain.NewValidationError("invalid status filter", map[string]any{
				"fields": map[string]string{"status": "must be PENDING, ALLOCATED, PICKED, DISPATCHED, or CANCELLED"},
			}))
			return
		}
		statusPtr = &st
	}

	items, total, err := h.uc.ListOrders(r.Context(), domain.OutboundOrderFilter{
		Status: statusPtr,
		Page:   pag.Page,
		Limit:  pag.Limit,
	})
	if err != nil {
		WriteError(w, r, h.logger, err)
		return
	}

	WritePaginatedJSON(w, r, http.StatusOK, items, domain.PageMeta{
		Page:  pag.Page,
		Limit: pag.Limit,
		Total: total,
	})
}

func (h *OutboundHandler) GetOrder(w http.ResponseWriter, r *http.Request) {
	orderID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		WriteError(w, r, h.logger, domain.NewValidationError("invalid order id", map[string]any{
			"fields": map[string]string{"id": "must be a valid UUID"},
		}))
		return
	}

	order, err := h.uc.GetOrder(r.Context(), orderID)
	if err != nil {
		WriteError(w, r, h.logger, err)
		return
	}
	WriteJSON(w, r, http.StatusOK, order)
}

func (h *OutboundHandler) PickOrder(w http.ResponseWriter, r *http.Request) {
	h.handleOrderTransition(w, r, h.uc.PickOrder)
}

func (h *OutboundHandler) DispatchOrder(w http.ResponseWriter, r *http.Request) {
	h.handleOrderTransition(w, r, h.uc.DispatchOrder)
}

func (h *OutboundHandler) CancelOrder(w http.ResponseWriter, r *http.Request) {
	h.handleOrderTransition(w, r, h.uc.CancelOrder)
}

func (h *OutboundHandler) handleOrderTransition(
	w http.ResponseWriter,
	r *http.Request,
	fn func(ctx context.Context, id uuid.UUID) (*domain.OutboundOrderDetail, error),
) {
	orderID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		WriteError(w, r, h.logger, domain.NewValidationError("invalid order id", map[string]any{
			"fields": map[string]string{"id": "must be a valid UUID"},
		}))
		return
	}

	order, err := fn(r.Context(), orderID)
	if err != nil {
		WriteError(w, r, h.logger, err)
		return
	}
	WriteJSON(w, r, http.StatusOK, order)
}
