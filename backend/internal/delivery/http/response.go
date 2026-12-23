package httpdelivery

import (
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/nusawms/wms-backend/internal/domain"
)

type successEnvelope struct {
	Success bool             `json:"success"`
	Data    any              `json:"data"`
	Meta    *domain.PageMeta `json:"meta,omitempty"`
	TraceID string           `json:"trace_id"`
}

type errorBody struct {
	Code    domain.ErrorCode `json:"code"`
	Message string           `json:"message"`
	Details map[string]any   `json:"details,omitempty"`
}

type errorEnvelope struct {
	Success bool      `json:"success"`
	Error   errorBody `json:"error"`
	TraceID string    `json:"trace_id"`
}

func WriteJSON(w http.ResponseWriter, r *http.Request, status int, data any) {
	writeRawJSON(w, status, successEnvelope{
		Success: true,
		Data:    data,
		TraceID: domain.TraceIDFromContext(r.Context()),
	})
}

func WritePaginatedJSON(w http.ResponseWriter, r *http.Request, status int, data any, meta domain.PageMeta) {
	writeRawJSON(w, status, successEnvelope{
		Success: true,
		Data:    data,
		Meta:    &meta,
		TraceID: domain.TraceIDFromContext(r.Context()),
	})
}

func WriteError(w http.ResponseWriter, r *http.Request, logger *slog.Logger, err error) {
	traceID := domain.TraceIDFromContext(r.Context())
	if appErr, ok := domain.AsAppError(err); ok {
		writeRawJSON(w, appErr.HTTPStatus, errorEnvelope{
			Success: false,
			Error: errorBody{
				Code:    appErr.Code,
				Message: appErr.Message,
				Details: appErr.Details,
			},
			TraceID: traceID,
		})
		return
	}

	logger.Error("unhandled http error",
		slog.String("trace_id", traceID),
		slog.String("method", r.Method),
		slog.String("path", r.URL.Path),
		slog.Any("error", err),
	)

	writeRawJSON(w, http.StatusInternalServerError, errorEnvelope{
		Success: false,
		Error: errorBody{
			Code:    domain.ErrCodeInternalError,
			Message: "internal server error",
		},
		TraceID: traceID,
	})
}

func writeRawJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
