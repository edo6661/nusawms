package httpdelivery

import (
	"encoding/json"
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
	chaosUC  *usecase.ChaosUsecase
	logger   *slog.Logger
}

func NewChaosHandler(eventsUC *usecase.EventUsecase, logger *slog.Logger, chaosUC ...*usecase.ChaosUsecase) *ChaosHandler {
	var c *usecase.ChaosUsecase
	if len(chaosUC) > 0 {
		c = chaosUC[0]
	}
	return &ChaosHandler{
		eventsUC: eventsUC,
		chaosUC:  c,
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
	var (
		res domain.PoisonPillAccepted
		err error
	)
	if h.chaosUC != nil {
		res, err = h.chaosUC.InjectPoisonPill(r.Context())
	} else {
		res, err = h.eventsUC.InjectPoisonPill(r.Context())
	}
	if err != nil {
		WriteError(w, r, h.logger, err)
		return
	}
	WriteJSON(w, r, http.StatusAccepted, res)
}

func (h *ChaosHandler) RunBattleTest(w http.ResponseWriter, r *http.Request) {
	res, err := h.chaosUC.RunBattleTest(r.Context())
	if err != nil {
		WriteError(w, r, h.logger, err)
		return
	}
	WriteJSON(w, r, http.StatusOK, res)
}

func (h *ChaosHandler) GetCircuitBreaker(w http.ResponseWriter, r *http.Request) {
	WriteJSON(w, r, http.StatusOK, h.chaosUC.GetCircuitBreakerStatus())
}

type setCircuitBreakerModeRequest struct {
	Mode string `json:"mode"`
}

func (h *ChaosHandler) SetCircuitBreakerMode(w http.ResponseWriter, r *http.Request) {
	var req setCircuitBreakerModeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		WriteError(w, r, h.logger, domain.NewValidationError("invalid request body", map[string]any{
			"reason": "malformed json",
		}))
		return
	}

	mode := domain.CourierChaosMode(strings.TrimSpace(req.Mode))
	if !mode.IsValid() {
		WriteError(w, r, h.logger, domain.NewValidationError("invalid courier chaos mode", map[string]any{
			"fields": map[string]string{"mode": "must be HEALTHY, ERROR, or DELAY_5S"},
		}))
		return
	}

	status, err := h.chaosUC.SetCircuitBreakerMode(mode)
	if err != nil {
		WriteError(w, r, h.logger, err)
		return
	}
	WriteJSON(w, r, http.StatusOK, status)
}

func (h *ChaosHandler) ProbeCircuitBreaker(w http.ResponseWriter, r *http.Request) {
	res, err := h.chaosUC.ProbeCircuitBreaker(r.Context())
	if err != nil {
		WriteError(w, r, h.logger, err)
		return
	}
	WriteJSON(w, r, http.StatusOK, res)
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
