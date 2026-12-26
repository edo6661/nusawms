package infrastructure

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"math/big"
	"strings"
	"sync"
	"time"

	"github.com/nusawms/wms-backend/internal/domain"
	"github.com/sony/gobreaker/v2"
)

type CourierConfig struct {
	AutoRevertDuration  time.Duration
	DelayDuration       time.Duration
	CallTimeout         time.Duration
	MaxRetries          int
	BaseBackoff         time.Duration
	BreakerTimeout      time.Duration
	FailureTripCount    uint32
	HalfOpenMaxRequests uint32
}

func DefaultCourierConfig() CourierConfig {
	return CourierConfig{
		AutoRevertDuration:  2 * time.Minute,
		DelayDuration:       5 * time.Second,
		CallTimeout:         2 * time.Second,
		MaxRetries:          2,
		BaseBackoff:         50 * time.Millisecond,
		BreakerTimeout:      15 * time.Second,
		FailureTripCount:    3,
		HalfOpenMaxRequests: 1,
	}
}

type MockCourierClient struct {
	cfg     CourierConfig
	metrics domain.MetricsRecorder
	cb      *gobreaker.CircuitBreaker[string]

	mu         sync.Mutex
	mode       domain.CourierChaosMode
	revertAt   time.Time
	revertGen  uint64
	revertStop *time.Timer
}

func NewMockCourierClient(metrics ...domain.MetricsRecorder) *MockCourierClient {
	var m domain.MetricsRecorder
	if len(metrics) > 0 {
		m = metrics[0]
	}
	return NewMockCourierClientWithConfig(m, DefaultCourierConfig())
}

func NewMockCourierClientWithConfig(metrics domain.MetricsRecorder, cfg CourierConfig) *MockCourierClient {

	c := &MockCourierClient{
		cfg:     cfg,
		metrics: metrics,
		mode:    domain.CourierChaosModeHealthy,
	}

	settings := gobreaker.Settings{
		Name:        "nusawms-courier",
		MaxRequests: cfg.HalfOpenMaxRequests,
		Timeout:     cfg.BreakerTimeout,
		ReadyToTrip: func(counts gobreaker.Counts) bool {
			return counts.ConsecutiveFailures >= cfg.FailureTripCount
		},
		OnStateChange: func(_ string, _ gobreaker.State, to gobreaker.State) {
			if to == gobreaker.StateOpen && c.metrics != nil {
				c.metrics.IncCircuitBreakerTrip()
			}
		},
	}

	c.cb = gobreaker.NewCircuitBreaker[string](settings)
	return c
}

func (c *MockCourierClient) CreateShipment(ctx context.Context, order domain.OutboundOrderSummary) (string, error) {
	trackingNo, err := c.cb.Execute(func() (string, error) {
		return c.executeWithRetry(ctx, order.OrderNo)
	})
	if err != nil {
		return "", domain.NewCourierUnavailableError(mapBreakerState(c.cb.State()), c.currentMode())
	}
	return trackingNo, nil
}

func (c *MockCourierClient) Status() domain.CircuitBreakerStatus {
	c.mu.Lock()
	mode := c.mode
	revertAt := c.revertAt
	c.mu.Unlock()

	autoRevertSec := 0
	if mode != domain.CourierChaosModeHealthy && !revertAt.IsZero() {
		remaining := time.Until(revertAt)
		if remaining > 0 {
			autoRevertSec = int(math.Ceil(remaining.Seconds()))
		}
	}

	counts := c.cb.Counts()
	return domain.CircuitBreakerStatus{
		State:               mapBreakerState(c.cb.State()),
		Mode:                mode,
		AutoRevertInSeconds: autoRevertSec,
		Counts: domain.CircuitBreakerCounts{
			Requests:             counts.Requests,
			TotalSuccesses:       counts.TotalSuccesses,
			TotalFailures:        counts.TotalFailures,
			ConsecutiveSuccesses: counts.ConsecutiveSuccesses,
			ConsecutiveFailures:  counts.ConsecutiveFailures,
		},
	}
}

func (c *MockCourierClient) SetMode(mode domain.CourierChaosMode) (domain.CircuitBreakerStatus, error) {
	if !mode.IsValid() {
		return domain.CircuitBreakerStatus{}, domain.NewValidationError("invalid courier chaos mode", map[string]any{
			"fields": map[string]string{"mode": "must be HEALTHY, ERROR, or DELAY_5S"},
		})
	}

	c.mu.Lock()
	// changing the fault type keeps the running deadline, so repeated calls cannot hold the demo broken
	if mode != domain.CourierChaosModeHealthy && c.mode != domain.CourierChaosModeHealthy && c.revertStop != nil {
		c.mode = mode
		c.mu.Unlock()
		return c.Status(), nil
	}
	if c.revertStop != nil {
		c.revertStop.Stop()
		c.revertStop = nil
	}
	c.revertGen++
	gen := c.revertGen
	c.mode = mode

	if mode == domain.CourierChaosModeHealthy {
		c.revertAt = time.Time{}
	} else {
		c.revertAt = time.Now().Add(c.cfg.AutoRevertDuration)
		c.revertStop = time.AfterFunc(c.cfg.AutoRevertDuration, func() {
			c.mu.Lock()
			defer c.mu.Unlock()
			if c.revertGen == gen {
				c.mode = domain.CourierChaosModeHealthy
				c.revertAt = time.Time{}
				c.revertStop = nil
			}
		})
	}
	c.mu.Unlock()

	return c.Status(), nil
}

func (c *MockCourierClient) Probe(ctx context.Context) (domain.CourierProbeResult, error) {
	start := time.Now()
	trackingNo, err := c.CreateShipment(ctx, domain.OutboundOrderSummary{})
	if err != nil {
		return domain.CourierProbeResult{}, err
	}
	return domain.CourierProbeResult{
		TrackingNumber: trackingNo,
		LatencyMs:      time.Since(start).Milliseconds(),
		Breaker:        c.Status(),
	}, nil
}

func (c *MockCourierClient) currentMode() domain.CourierChaosMode {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.mode
}

func (c *MockCourierClient) executeWithRetry(ctx context.Context, orderNo string) (string, error) {
	var lastErr error
	attempts := 1 + c.cfg.MaxRetries
	if attempts < 1 {
		attempts = 1
	}

	for attempt := 0; attempt < attempts; attempt++ {
		if err := ctx.Err(); err != nil {
			return "", err
		}

		res, err := c.singleAttempt(ctx, orderNo)
		if err == nil {
			return res, nil
		}
		lastErr = err

		if attempt < attempts-1 {
			backoff := c.backoffWithJitter(attempt)
			timer := time.NewTimer(backoff)
			select {
			case <-ctx.Done():
				timer.Stop()
				return "", ctx.Err()
			case <-timer.C:
			}
		}
	}

	return "", lastErr
}

func (c *MockCourierClient) singleAttempt(ctx context.Context, orderNo string) (string, error) {
	mode := c.currentMode()

	switch mode {
	case domain.CourierChaosModeError:
		return "", errors.New("simulated courier 503 error")
	case domain.CourierChaosModeDelay5S:
		callCtx := ctx
		var cancel context.CancelFunc
		if c.cfg.CallTimeout > 0 {
			callCtx, cancel = context.WithTimeout(ctx, c.cfg.CallTimeout)
			defer cancel()
		}

		timer := time.NewTimer(c.cfg.DelayDuration)
		defer timer.Stop()

		select {
		case <-callCtx.Done():
			return "", callCtx.Err()
		case <-timer.C:
		}
	}

	// like a carrier that honors a client reference, retrying one order never books a second shipment
	if orderNo != "" {
		sum := sha256.Sum256([]byte(orderNo))
		return "NSX-" + strings.ToUpper(hex.EncodeToString(sum[:4])), nil
	}

	var b [4]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("generate tracking suffix: %w", err)
	}
	return "NSX-" + strings.ToUpper(hex.EncodeToString(b[:])), nil
}

func (c *MockCourierClient) backoffWithJitter(attempt int) time.Duration {
	if c.cfg.BaseBackoff <= 0 {
		return 0
	}
	base := c.cfg.BaseBackoff * time.Duration(1<<attempt)
	jitterMax := int64(base / 2)
	if jitterMax <= 0 {
		return base
	}
	n, err := rand.Int(rand.Reader, big.NewInt(jitterMax))
	if err != nil {
		return base
	}
	return base + time.Duration(n.Int64())
}

func mapBreakerState(state gobreaker.State) domain.CircuitBreakerState {
	switch state {
	case gobreaker.StateOpen:
		return domain.CircuitBreakerStateOpen
	case gobreaker.StateHalfOpen:
		return domain.CircuitBreakerStateHalfOpen
	default:
		return domain.CircuitBreakerStateClosed
	}
}
