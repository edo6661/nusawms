package usecase_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/nusawms/wms-backend/internal/domain"
	"github.com/nusawms/wms-backend/internal/infrastructure"
	"github.com/nusawms/wms-backend/internal/repository"
	"github.com/nusawms/wms-backend/internal/usecase"
)

func TestChaosUsecase_BattleTest50vs5AndCooldown(t *testing.T) {
	pool := setupTestPostgres(t)
	ctx := context.Background()

	var locID, prodID uuid.UUID
	err := pool.QueryRow(ctx, `
		INSERT INTO locations (code, zone, aisle, rack, bin, max_capacity, location_type)
		VALUES ('ZN-C-R01-B01', 'ZN-C', 'A03', 'R01', 'B01', 50, 'STORAGE')
		RETURNING id
	`).Scan(&locID)
	if err != nil {
		t.Fatalf("seed battle location: %v", err)
	}

	err = pool.QueryRow(ctx, `
		INSERT INTO products (sku, barcode, name, base_unit, min_stock_threshold)
		VALUES ('SKU-BATTLE-001', '8991009990001', 'Chaos Lab Concurrency Test Unit', 'PCS', 5)
		RETURNING id
	`).Scan(&prodID)
	if err != nil {
		t.Fatalf("seed battle product: %v", err)
	}

	expiry := time.Now().AddDate(0, 0, 30)
	seedOutboundBatch(t, pool, locID, prodID, "LOT-BATTLE-001", &expiry, domain.BatchStatusAvailable, 5)

	metrics := infrastructure.NewMetrics()
	txMgr := repository.NewPostgresTxManager(pool)
	outboundRepo := repository.NewPostgresOutboundRepository(pool)
	courier := infrastructure.NewMockCourierClient(metrics)
	outboundUC := usecase.NewOutboundUsecase(txMgr, outboundRepo, courier, metrics)
	chaosRepo := repository.NewPostgresChaosRepository(pool)
	cooldown := infrastructure.NewInMemoryCooldownGuard(10 * time.Second)
	chaosUC := usecase.NewChaosUsecase(txMgr, chaosRepo, outboundUC, nil, courier, cooldown)

	res, err := chaosUC.RunBattleTest(ctx)
	if err != nil {
		t.Fatalf("RunBattleTest failed: %v", err)
	}

	if res.SKU != domain.BattleTestSKU || res.InitialStock != 5 || res.TotalRequests != 50 {
		t.Fatalf("unexpected metadata: %+v", res)
	}
	if res.Succeeded != 5 || res.RejectedConflict != 45 {
		t.Fatalf("expected succeeded=5 rejected_conflict=45, got %+v", res)
	}
	if res.FinalAvailable != 0 || res.Oversell != 0 || res.Deadlocks != 0 || res.UnexpectedErrors != 0 {
		t.Fatalf("expected zero oversell/deadlocks/final_available, got %+v", res)
	}

	_, err = chaosUC.RunBattleTest(ctx)
	appErr, ok := domain.AsAppError(err)
	if !ok || appErr.Code != domain.ErrCodeCooldownActive || appErr.HTTPStatus != 429 {
		t.Fatalf("expected 429 COOLDOWN_ACTIVE on immediate retry, got %v", err)
	}
	retryAfter, _ := appErr.Details["retry_after_seconds"].(int)
	if retryAfter <= 0 {
		t.Fatalf("expected retry_after_seconds > 0, got %v", appErr.Details)
	}
}
