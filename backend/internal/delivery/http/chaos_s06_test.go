package httpdelivery_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	httpdelivery "github.com/nusawms/wms-backend/internal/delivery/http"
	"github.com/nusawms/wms-backend/internal/domain"
	"github.com/nusawms/wms-backend/internal/infrastructure"
	"github.com/nusawms/wms-backend/internal/usecase"
)

type noopReadiness struct{}

func (noopReadiness) CheckPostgres(context.Context) error { return nil }
func (noopReadiness) CheckRabbitMQ(context.Context) error { return nil }

func TestChaosS06EndpointsAndMetrics(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	metrics := infrastructure.NewMetrics()
	courier := infrastructure.NewMockCourierClientWithConfig(metrics, infrastructure.CourierConfig{
		AutoRevertDuration:  500 * time.Millisecond,
		DelayDuration:       100 * time.Millisecond,
		CallTimeout:         25 * time.Millisecond,
		MaxRetries:          0,
		BaseBackoff:         0,
		BreakerTimeout:      50 * time.Millisecond,
		FailureTripCount:    2,
		HalfOpenMaxRequests: 1,
	})
	cooldown := infrastructure.NewInMemoryCooldownGuard(10 * time.Second)
	chaosUC := usecase.NewChaosUsecase(nil, nil, nil, nil, courier, cooldown)

	router := httpdelivery.NewRouter(httpdelivery.RouterDeps{
		Logger:         logger,
		HealthHandler:  httpdelivery.NewHealthHandler(noopReadiness{}),
		MetricsHandler: metrics.Handler(),
		ChaosHandler:   httpdelivery.NewChaosHandler(nil, logger, chaosUC),
	})

	// 1. GET /api/v1/chaos/circuit-breaker -> 200 CLOSED/HEALTHY
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/chaos/circuit-breaker", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET circuit-breaker status = %d, want 200", rec.Code)
	}

	// 2. POST /api/v1/chaos/circuit-breaker/mode invalid -> 400 VALIDATION_ERROR
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/chaos/circuit-breaker/mode", strings.NewReader(`{"mode":"BOGUS"}`)))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("POST invalid mode status = %d, want 400", rec.Code)
	}

	// 3. POST /api/v1/chaos/circuit-breaker/mode ERROR -> 200, then probe twice -> OPEN -> 503
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/chaos/circuit-breaker/mode", strings.NewReader(`{"mode":"ERROR"}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("POST ERROR mode status = %d, want 200", rec.Code)
	}

	for i := 0; i < 2; i++ {
		rec = httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/chaos/circuit-breaker/probe", nil))
		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("probe %d status = %d, want 503", i+1, rec.Code)
		}
	}

	// 4. GET /api/v1/chaos/circuit-breaker -> OPEN
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/chaos/circuit-breaker", nil))
	var cbEnv struct {
		Success bool                        `json:"success"`
		Data    domain.CircuitBreakerStatus `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &cbEnv); err != nil {
		t.Fatalf("unmarshal cb status: %v", err)
	}
	if cbEnv.Data.State != domain.CircuitBreakerStateOpen {
		t.Fatalf("expected OPEN state, got %s", cbEnv.Data.State)
	}

	// 5. GET /metrics -> 200 with nusawms_circuit_breaker_trips_total 1
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /metrics status = %d, want 200", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "nusawms_circuit_breaker_trips_total 1") {
		t.Fatalf("metrics missing trip counter")
	}
}
