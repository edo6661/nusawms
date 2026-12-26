package domain

import (
	"context"

	"github.com/google/uuid"
)

const (
	BattleTestSKU             = "SKU-BATTLE-001"
	BattleTestInitialStock    = 5
	BattleTestTotalRequests   = 50
	ChaosCooldownSeconds      = 10
	CooldownActionBattleTest  = "battle_test"
	CooldownActionPoisonPill  = "poison_pill"
)

type CircuitBreakerCounts struct {
	Requests             uint32 `json:"requests"`
	TotalSuccesses       uint32 `json:"total_successes"`
	TotalFailures        uint32 `json:"total_failures"`
	ConsecutiveSuccesses uint32 `json:"consecutive_successes"`
	ConsecutiveFailures  uint32 `json:"consecutive_failures"`
}

type CircuitBreakerStatus struct {
	State               CircuitBreakerState  `json:"state"`
	Mode                CourierChaosMode     `json:"mode"`
	AutoRevertInSeconds int                  `json:"auto_revert_in_seconds"`
	Counts              CircuitBreakerCounts `json:"counts"`
}

type CourierProbeResult struct {
	TrackingNumber string               `json:"tracking_number"`
	LatencyMs      int64                `json:"latency_ms"`
	Breaker        CircuitBreakerStatus `json:"breaker"`
}

type BattleTestResult struct {
	SKU              string `json:"sku"`
	InitialStock     int    `json:"initial_stock"`
	TotalRequests    int    `json:"total_requests"`
	Succeeded        int    `json:"succeeded"`
	RejectedConflict int    `json:"rejected_conflict"`
	FinalAvailable   int    `json:"final_available"`
	Oversell         int    `json:"oversell"`
	Deadlocks        int    `json:"deadlocks"`
	UnexpectedErrors int    `json:"unexpected_errors"`
	DurationMs       int64  `json:"duration_ms"`
	CooldownSeconds  int    `json:"cooldown_seconds"`
}

type ChaosCourierController interface {
	Status() CircuitBreakerStatus
	SetMode(mode CourierChaosMode) (CircuitBreakerStatus, error)
	Probe(ctx context.Context) (CourierProbeResult, error)
}

type CooldownGuard interface {
	Allow(action string) (allowed bool, retryAfterSeconds int)
}

type MetricsRecorder interface {
	IncAllocation()
	IncDLQEvent()
	IncCircuitBreakerTrip()
}

type ChaosRepository interface {
	ResetBattleTestProduct(ctx context.Context, sku string, targetQty int) (uuid.UUID, error)
	GetProductAvailableStock(ctx context.Context, productID uuid.UUID) (int, error)
}
