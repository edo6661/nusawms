package infrastructure_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/nusawms/wms-backend/internal/domain"
	"github.com/nusawms/wms-backend/internal/infrastructure"
)

func TestMockCourierClient_CircuitBreakerTransitionsAndMetrics(t *testing.T) {
	metrics := infrastructure.NewMetrics()
	courier := infrastructure.NewMockCourierClientWithConfig(metrics, infrastructure.CourierConfig{
		AutoRevertDuration:  500 * time.Millisecond,
		DelayDuration:       150 * time.Millisecond,
		CallTimeout:         30 * time.Millisecond,
		MaxRetries:          1,
		BaseBackoff:         5 * time.Millisecond,
		BreakerTimeout:      60 * time.Millisecond,
		FailureTripCount:    3,
		HalfOpenMaxRequests: 1,
	})

	status := courier.Status()
	if status.State != domain.CircuitBreakerStateClosed || status.Mode != domain.CourierChaosModeHealthy {
		t.Fatalf("unexpected initial status: %+v", status)
	}

	probe, err := courier.Probe(context.Background())
	if err != nil {
		t.Fatalf("healthy probe failed: %v", err)
	}
	if !strings.HasPrefix(probe.TrackingNumber, "NSX-") {
		t.Fatalf("unexpected tracking number: %s", probe.TrackingNumber)
	}

	if _, err := courier.SetMode(domain.CourierChaosModeError); err != nil {
		t.Fatalf("set error mode: %v", err)
	}

	for i := 0; i < 3; i++ {
		_, err := courier.Probe(context.Background())
		appErr, ok := domain.AsAppError(err)
		if !ok || appErr.Code != domain.ErrCodeCourierUnavailable || appErr.HTTPStatus != 503 {
			t.Fatalf("probe %d: expected 503 COURIER_UNAVAILABLE, got %v", i+1, err)
		}
	}

	if st := courier.Status(); st.State != domain.CircuitBreakerStateOpen {
		t.Fatalf("expected OPEN state after 3 failures, got %s", st.State)
	}

	_, err = courier.Probe(context.Background())
	appErr, ok := domain.AsAppError(err)
	if !ok || appErr.Code != domain.ErrCodeCourierUnavailable {
		t.Fatalf("expected fast-fail 503, got %v", err)
	}
	if appErr.Details["breaker_state"] != string(domain.CircuitBreakerStateOpen) {
		t.Fatalf("expected breaker_state=OPEN in details, got %v", appErr.Details)
	}

	time.Sleep(80 * time.Millisecond)

	if _, err := courier.SetMode(domain.CourierChaosModeHealthy); err != nil {
		t.Fatalf("set healthy mode: %v", err)
	}
	if _, err := courier.Probe(context.Background()); err != nil {
		t.Fatalf("half-open recovery probe failed: %v", err)
	}
	if st := courier.Status(); st.State != domain.CircuitBreakerStateClosed {
		t.Fatalf("expected CLOSED state after recovery, got %s", st.State)
	}

	rec := httptest.NewRecorder()
	metrics.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("metrics status = %d, want 200", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "nusawms_circuit_breaker_trips_total 1") {
		t.Fatalf("expected nusawms_circuit_breaker_trips_total 1 in metrics:\n%s", rec.Body.String())
	}
}

func TestMockCourierClient_DelayTimeoutAndAutoRevert(t *testing.T) {
	courier := infrastructure.NewMockCourierClientWithConfig(nil, infrastructure.CourierConfig{
		AutoRevertDuration:  120 * time.Millisecond,
		DelayDuration:       200 * time.Millisecond,
		CallTimeout:         25 * time.Millisecond,
		MaxRetries:          0,
		BaseBackoff:         0,
		BreakerTimeout:      100 * time.Millisecond,
		FailureTripCount:    3,
		HalfOpenMaxRequests: 1,
	})

	st, err := courier.SetMode(domain.CourierChaosModeDelay5S)
	if err != nil {
		t.Fatalf("set delay mode: %v", err)
	}
	if st.Mode != domain.CourierChaosModeDelay5S || st.AutoRevertInSeconds < 1 {
		t.Fatalf("unexpected delay mode status: %+v", st)
	}

	_, err = courier.Probe(context.Background())
	appErr, ok := domain.AsAppError(err)
	if !ok || appErr.Code != domain.ErrCodeCourierUnavailable {
		t.Fatalf("expected 503 COURIER_UNAVAILABLE on delay timeout, got %v", err)
	}

	reverted := courier.Status()
	for deadline := time.Now().Add(3 * time.Second); reverted.Mode != domain.CourierChaosModeHealthy && time.Now().Before(deadline); {
		time.Sleep(10 * time.Millisecond)
		reverted = courier.Status()
	}
	if reverted.Mode != domain.CourierChaosModeHealthy {
		t.Fatalf("expected auto-revert to HEALTHY, got %s", reverted.Mode)
	}
	if reverted.AutoRevertInSeconds != 0 {
		t.Fatalf("expected auto_revert_in_seconds=0 after revert, got %d", reverted.AutoRevertInSeconds)
	}
}

func TestInMemoryCooldownGuard(t *testing.T) {
	now := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	guard := infrastructure.NewInMemoryCooldownGuardWithClock(10*time.Second, func() time.Time {
		return now
	})

	if ok, retry := guard.Allow(domain.CooldownActionBattleTest); !ok || retry != 0 {
		t.Fatalf("first call should be allowed, got ok=%v retry=%d", ok, retry)
	}

	now = now.Add(3 * time.Second)
	if ok, retry := guard.Allow(domain.CooldownActionBattleTest); ok || retry != 7 {
		t.Fatalf("second call should be blocked with retry=7, got ok=%v retry=%d", ok, retry)
	}

	if ok, retry := guard.Allow(domain.CooldownActionPoisonPill); !ok || retry != 0 {
		t.Fatalf("independent action should be allowed, got ok=%v retry=%d", ok, retry)
	}

	now = now.Add(7 * time.Second)
	if ok, retry := guard.Allow(domain.CooldownActionBattleTest); !ok || retry != 0 {
		t.Fatalf("call after 10s should be allowed, got ok=%v retry=%d", ok, retry)
	}
}

func TestMetricsHandler(t *testing.T) {
	metrics := infrastructure.NewMetrics()
	metrics.IncAllocation()
	metrics.IncAllocation()
	metrics.IncDLQEvent()
	metrics.IncCircuitBreakerTrip()

	rec := httptest.NewRecorder()
	metrics.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}

	body := rec.Body.String()
	for _, want := range []string{
		"go_goroutines",
		"nusawms_allocations_total 2",
		"nusawms_dlq_events_total 1",
		"nusawms_circuit_breaker_trips_total 1",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("metrics output missing %q", want)
		}
	}
}

func TestMockCourierClient_RetryKeepsTrackingNumberAndDeadline(t *testing.T) {
	cfg := infrastructure.DefaultCourierConfig()
	cfg.AutoRevertDuration = 300 * time.Millisecond
	c := infrastructure.NewMockCourierClientWithConfig(nil, cfg)

	order := domain.OutboundOrderSummary{OrderNo: "OUT-20260101-ABCDEF"}
	first, err := c.CreateShipment(context.Background(), order)
	if err != nil {
		t.Fatalf("CreateShipment: %v", err)
	}
	second, err := c.CreateShipment(context.Background(), order)
	if err != nil || first != second {
		t.Fatalf("retry tracking = %q (%v), want %q", second, err, first)
	}

	deadline := time.Now().Add(2 * time.Second)
	modes := []domain.CourierChaosMode{domain.CourierChaosModeError, domain.CourierChaosModeDelay5S}
	if _, err := c.SetMode(modes[0]); err != nil {
		t.Fatalf("SetMode: %v", err)
	}
	for i := 0; c.Status().Mode != domain.CourierChaosModeHealthy; i++ {
		if time.Now().After(deadline) {
			t.Fatal("switching fault modes kept the simulated fault alive")
		}
		time.Sleep(100 * time.Millisecond)
		if c.Status().Mode != domain.CourierChaosModeHealthy {
			if _, err := c.SetMode(modes[i%2]); err != nil {
				t.Fatalf("SetMode: %v", err)
			}
		}
	}
}
