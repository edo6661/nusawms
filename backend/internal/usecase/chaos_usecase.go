package usecase

import (
	"context"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/nusawms/wms-backend/internal/domain"
)

type ChaosUsecase struct {
	txMgr      domain.TxManager
	repo       domain.ChaosRepository
	outboundUC *OutboundUsecase
	eventsUC   *EventUsecase
	courier    domain.ChaosCourierController
	cooldown   domain.CooldownGuard
}

func NewChaosUsecase(
	txMgr domain.TxManager,
	repo domain.ChaosRepository,
	outboundUC *OutboundUsecase,
	eventsUC *EventUsecase,
	courier domain.ChaosCourierController,
	cooldown domain.CooldownGuard,
) *ChaosUsecase {
	return &ChaosUsecase{
		txMgr:      txMgr,
		repo:       repo,
		outboundUC: outboundUC,
		eventsUC:   eventsUC,
		courier:    courier,
		cooldown:   cooldown,
	}
}

func (u *ChaosUsecase) RunBattleTest(ctx context.Context) (*domain.BattleTestResult, error) {
	if u.cooldown != nil {
		if ok, retryAfter := u.cooldown.Allow(domain.CooldownActionBattleTest); !ok {
			return nil, domain.NewCooldownActiveError(domain.CooldownActionBattleTest, retryAfter)
		}
	}

	var productID uuid.UUID
	err := u.txMgr.WithinTransaction(ctx, func(txCtx context.Context) error {
		id, resetErr := u.repo.ResetBattleTestProduct(txCtx, domain.BattleTestSKU, domain.BattleTestInitialStock)
		if resetErr != nil {
			return resetErr
		}
		productID = id
		return nil
	})
	if err != nil {
		return nil, err
	}

	// measured, not assumed, so the oversell verdict compares against what was really sellable
	initialAvailable, err := u.repo.GetProductAvailableStock(ctx, productID)
	if err != nil {
		return nil, err
	}

	startTime := time.Now()
	ready := make(chan struct{})
	var wg sync.WaitGroup

	var succeeded atomic.Int64
	var rejectedConflict atomic.Int64
	var deadlocks atomic.Int64
	var unexpected atomic.Int64

	for i := 0; i < domain.BattleTestTotalRequests; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-ready

			_, allocErr := u.outboundUC.CreateOrder(ctx, domain.CreateOutboundOrderCommand{
				Items: []domain.CreateOutboundItemInput{
					{
						ProductID:    productID,
						QtyRequested: 1,
					},
				},
			})
			if allocErr == nil {
				succeeded.Add(1)
				return
			}

			if appErr, ok := domain.AsAppError(allocErr); ok && appErr.Code == domain.ErrCodeInsufficientStock {
				rejectedConflict.Add(1)
				return
			}

			errMsg := strings.ToLower(allocErr.Error())
			if strings.Contains(errMsg, "40p01") || strings.Contains(errMsg, "deadlock") {
				deadlocks.Add(1)
				return
			}
			unexpected.Add(1)
		}()
	}

	close(ready)
	wg.Wait()
	durationMs := time.Since(startTime).Milliseconds()

	finalAvailable, err := u.repo.GetProductAvailableStock(ctx, productID)
	if err != nil {
		return nil, err
	}

	succ := int(succeeded.Load())
	oversell := 0
	if succ > initialAvailable {
		oversell = succ - initialAvailable
	}

	return &domain.BattleTestResult{
		SKU:              domain.BattleTestSKU,
		InitialStock:     initialAvailable,
		TotalRequests:    domain.BattleTestTotalRequests,
		Succeeded:        succ,
		RejectedConflict: int(rejectedConflict.Load()),
		FinalAvailable:   finalAvailable,
		Oversell:         oversell,
		Deadlocks:        int(deadlocks.Load()),
		UnexpectedErrors: int(unexpected.Load()),
		DurationMs:       durationMs,
		CooldownSeconds:  domain.ChaosCooldownSeconds,
	}, nil
}

func (u *ChaosUsecase) InjectPoisonPill(ctx context.Context) (domain.PoisonPillAccepted, error) {
	if u.cooldown != nil {
		if ok, retryAfter := u.cooldown.Allow(domain.CooldownActionPoisonPill); !ok {
			return domain.PoisonPillAccepted{}, domain.NewCooldownActiveError(domain.CooldownActionPoisonPill, retryAfter)
		}
	}
	return u.eventsUC.InjectPoisonPill(ctx)
}

func (u *ChaosUsecase) GetCircuitBreakerStatus() domain.CircuitBreakerStatus {
	return u.courier.Status()
}

func (u *ChaosUsecase) SetCircuitBreakerMode(mode domain.CourierChaosMode) (domain.CircuitBreakerStatus, error) {
	return u.courier.SetMode(mode)
}

func (u *ChaosUsecase) ProbeCircuitBreaker(ctx context.Context) (domain.CourierProbeResult, error) {
	return u.courier.Probe(ctx)
}
