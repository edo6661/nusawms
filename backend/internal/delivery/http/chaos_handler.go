package httpdelivery

import (
	"log/slog"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/nusawms/wms-backend/internal/domain"
	"github.com/nusawms/wms-backend/internal/usecase"
)

type ChaosHandler struct {
	eventsUC *usecase.EventUsecase
	logger   *slog.Logger
}

func NewChaosHandler(eventsUC *usecase.EventUsecase, logger *slog.Logger) *ChaosHandler {
	return &ChaosHandler{
		eventsUC: eventsUC,
		logger:   logger,
	}
}

func (h *ChaosHandler) ListDLQ(w http.ResponseWriter, r *http.Request) {
	pag, err := parsePagination(r)
	if err != nil {
		WriteError(w, r, h.logger, err)
		return
	}

	var statusPtr *domain.DeadLetterEventStatus
	if rawStatus := strings.TrimSpace(r.URL.Query().Get("status")); rawStatus != "" {
		st := domain.DeadLetterEventStatus(rawStatus)
		if !st.IsValid() {
			WriteError(w, r, h.logger, domain.NewValidationError("invalid status filter", map[string]any{
				"fields": map[string]string{"status": "must be PENDING_REPLAY, REPLAYED, or DISCARDED"},
			}))
			return
		}
		statusPtr = &st
	}

	items, total, err := h.eventsUC.ListDLQ(r.Context(), domain.DeadLetterFilter{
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

func (h *ChaosHandler) InjectPoisonPill(w http.ResponseWriter, r *http.Request) {
	res, err := h.eventsUC.InjectPoisonPill(r.Context())
	if err != nil {
		WriteError(w, r, h.logger, err)
		return
	}
	WriteJSON(w, r, http.StatusAccepted, res)
}

func (h *ChaosHandler) ReplayDLQ(w http.ResponseWriter, r *http.Request) {
	dlqID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		WriteError(w, r, h.logger, domain.NewValidationError("invalid dlq event id", map[string]any{
			"fields": map[string]string{"id": "must be a valid UUID"},
		}))
		return
	}

	res, err := h.eventsUC.ReplayDLQ(r.Context(), dlqID)
	if err != nil {
		WriteError(w, r, h.logger, err)
		return
	}
	WriteJSON(w, r, http.StatusOK, res)
}
