package httpdelivery

import (
	"context"
	"net/http"
	"time"

	"github.com/nusawms/wms-backend/internal/domain"
)

type HealthHandler struct {
	checker domain.ReadinessChecker
}

func NewHealthHandler(checker domain.ReadinessChecker) *HealthHandler {
	return &HealthHandler{checker: checker}
}

func (h *HealthHandler) Healthz(w http.ResponseWriter, r *http.Request) {
	WriteJSON(w, r, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *HealthHandler) Readyz(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()

	checks := map[string]string{
		"postgres": "ok",
		"rabbitmq": "ok",
	}
	ready := true

	if err := h.checker.CheckPostgres(ctx); err != nil {
		checks["postgres"] = "unavailable"
		ready = false
	}
	if err := h.checker.CheckRabbitMQ(ctx); err != nil {
		checks["rabbitmq"] = "unavailable"
		ready = false
	}

	if !ready {
		writeRawJSON(w, http.StatusServiceUnavailable, errorEnvelope{
			Success: false,
			Error: errorBody{
				Code:    domain.ErrCodeInternalError,
				Message: "service dependencies unavailable",
				Details: map[string]any{"checks": checks},
			},
			TraceID: domain.TraceIDFromContext(r.Context()),
		})
		return
	}

	WriteJSON(w, r, http.StatusOK, map[string]any{
		"status": "ready",
		"checks": checks,
	})
}
