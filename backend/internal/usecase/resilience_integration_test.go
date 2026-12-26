package usecase_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nusawms/wms-backend/internal/domain"
	"github.com/nusawms/wms-backend/internal/infrastructure"
	"github.com/nusawms/wms-backend/internal/repository"
	"github.com/nusawms/wms-backend/internal/usecase"
)

type stubPublisher struct {
	err error
}

func (p stubPublisher) Publish(context.Context, domain.OutboxEvent, string) error { return p.err }

func outboxState(t *testing.T, pool *pgxpool.Pool, id uuid.UUID) (status string, retries int) {
	t.Helper()
	if err := pool.QueryRow(context.Background(),
		`SELECT status, retry_count FROM outbox_events WHERE id = $1`, id).Scan(&status, &retries); err != nil {
		t.Fatalf("query outbox event: %v", err)
	}
	return status, retries
}

func TestOutboxKeepsEventsPendingWhileBrokerIsDown(t *testing.T) {
	pool := setupTestPostgres(t)
	ctx := context.Background()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	txMgr := repository.NewPostgresTxManager(pool)
	repo := repository.NewPostgresEventRepository(pool)

	down := usecase.NewEventUsecase(txMgr, repo, stubPublisher{err: domain.ErrBrokerUnavailable}, logger)
	accepted, err := down.InjectPoisonPill(ctx)
	if err != nil {
		t.Fatalf("InjectPoisonPill: %v", err)
	}
	for i := 0; i < 10; i++ {
		if _, err := down.ProcessOutboxBatch(ctx, 20, 3); !errors.Is(err, domain.ErrBrokerUnavailable) {
			t.Fatalf("batch %d err = %v, want ErrBrokerUnavailable", i, err)
		}
	}
	if status, retries := outboxState(t, pool, accepted.EventID); status != "PENDING" || retries != 0 {
		t.Fatalf("event during outage = (%s, %d), want (PENDING, 0)", status, retries)
	}

	rejecting := usecase.NewEventUsecase(txMgr, repo, stubPublisher{err: errors.New("nacked")}, logger)
	for i := 0; i < 3; i++ {
		if _, err := rejecting.ProcessOutboxBatch(ctx, 20, 3); err != nil {
			t.Fatalf("rejecting batch: %v", err)
		}
	}
	if status, _ := outboxState(t, pool, accepted.EventID); status != "FAILED" {
		t.Fatalf("event after repeated nacks = %s, want FAILED", status)
	}
}

func TestBrokerOutageRecovery(t *testing.T) {
	pool := setupTestPostgres(t)
	rmqURL, container := startTestRabbitMQ(t)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	ctx := context.Background()

	client, err := infrastructure.NewRabbitMQClient(rmqURL, logger)
	if err != nil {
		t.Fatalf("NewRabbitMQClient: %v", err)
	}
	t.Cleanup(func() { _ = client.Close() })

	uc := usecase.NewEventUsecase(
		repository.NewPostgresTxManager(pool), repository.NewPostgresEventRepository(pool), client, logger)

	workerCtx, cancel := context.WithCancel(ctx)
	var wg sync.WaitGroup
	wg.Add(3)
	go func() { defer wg.Done(); client.RunOutboxPoller(workerCtx, uc, 100*time.Millisecond, 20, 3) }()
	go func() { defer wg.Done(); _ = client.RunInboxConsumer(workerCtx, uc, 2, 10*time.Millisecond) }()
	go func() { defer wg.Done(); _ = client.RunDLQConsumer(workerCtx, uc) }()
	t.Cleanup(func() { cancel(); wg.Wait() })

	healthy := func() (bool, error) { return client.Healthy() == nil, nil }
	rabbitctl := func(command string) {
		t.Helper()
		code, out, err := container.Exec(ctx, []string{"rabbitmqctl", command})
		if err != nil || code != 0 {
			body, _ := io.ReadAll(out)
			t.Fatalf("rabbitmqctl %s: code=%d err=%v out=%s", command, code, err, body)
		}
	}

	waitUntil(t, 15*time.Second, healthy)
	rabbitctl("stop_app")
	waitUntil(t, 15*time.Second, func() (bool, error) { return client.Healthy() != nil, nil })

	accepted, err := uc.InjectPoisonPill(ctx)
	if err != nil {
		t.Fatalf("InjectPoisonPill during outage: %v", err)
	}
	time.Sleep(2 * time.Second)
	if status, retries := outboxState(t, pool, accepted.EventID); status != "PENDING" || retries != 0 {
		t.Fatalf("event during outage = (%s, %d), want (PENDING, 0)", status, retries)
	}

	rabbitctl("start_app")
	waitUntil(t, 45*time.Second, healthy)
	waitUntil(t, 30*time.Second, func() (bool, error) {
		var n int
		err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM dead_letter_events WHERE original_event_id = $1`, accepted.EventID).Scan(&n)
		return n == 1, err
	})
}

func TestCreateAndCancelDoNotDeadlock(t *testing.T) {
	pool := setupTestPostgres(t)
	ctx := context.Background()
	uc := usecase.NewOutboundUsecase(repository.NewPostgresTxManager(pool),
		repository.NewPostgresOutboundRepository(pool), infrastructure.NewMockCourierClient())

	loc := seedTestLocation(t, pool, "ZN-L-01", 10000)
	prod := seedTestProduct(t, pool, "SKU-LOCK-01", "8997000000001")
	// expiry order is the reverse of the id order, the case where two lock orders collide
	for i := 0; i < 6; i++ {
		_, err := pool.Exec(ctx, `
			INSERT INTO inventory_batches (id, location_id, product_id, batch_no, expiry_date, status, qty_on_hand, qty_reserved, version)
			VALUES ($1, $2, $3, $4, CURRENT_DATE + $5::int, 'AVAILABLE', 100, 0, 1)`,
			uuid.MustParse("00000000-0000-4000-8000-00000000000"+string(rune('1'+i))),
			loc, prod, "LOT-"+string(rune('A'+i)), 90-i)
		if err != nil {
			t.Fatalf("seed batch: %v", err)
		}
	}

	var wg sync.WaitGroup
	for w := 0; w < 8; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 15; i++ {
				res, err := uc.CreateOrder(ctx, domain.CreateOutboundOrderCommand{
					Items: []domain.CreateOutboundItemInput{{ProductID: prod, QtyRequested: 250}},
				})
				if err != nil {
					if appErr, ok := domain.AsAppError(err); ok && appErr.Code == domain.ErrCodeInsufficientStock {
						continue
					}
					t.Errorf("CreateOrder: %v", err)
					return
				}
				if _, err := uc.CancelOrder(ctx, res.Order.ID); err != nil {
					t.Errorf("CancelOrder: %v", err)
					return
				}
			}
		}()
	}
	wg.Wait()

	var reserved int
	if err := pool.QueryRow(ctx, `SELECT SUM(qty_reserved) FROM inventory_batches`).Scan(&reserved); err != nil {
		t.Fatalf("sum reserved: %v", err)
	}
	if reserved != 0 {
		t.Fatalf("reserved after all cancels = %d, want 0", reserved)
	}
}

func TestBattleResetKeepsOtherOrdersConsistent(t *testing.T) {
	pool := setupTestPostgres(t)
	ctx := context.Background()
	txMgr := repository.NewPostgresTxManager(pool)
	courier := infrastructure.NewMockCourierClient()
	outboundUC := usecase.NewOutboundUsecase(txMgr, repository.NewPostgresOutboundRepository(pool), courier)
	chaosUC := usecase.NewChaosUsecase(txMgr, repository.NewPostgresChaosRepository(pool), outboundUC, nil, courier, nil)

	loc := seedTestLocation(t, pool, "ZN-C-R01-B01", 500)
	other := seedTestLocation(t, pool, "ZN-C-R01-B02", 500)
	battle := seedTestProduct(t, pool, domain.BattleTestSKU, "8991009990001")
	normal := seedTestProduct(t, pool, "SKU-NORMAL-01", "8997000000002")
	soon := time.Now().AddDate(0, 0, 10)
	later := time.Now().AddDate(0, 0, 60)
	extra := seedOutboundBatch(t, pool, other, battle, "LOT-EXTRA", &soon, domain.BatchStatusAvailable, 7)
	held := seedOutboundBatch(t, pool, other, battle, "LOT-HELD", &soon, domain.BatchStatusHold, 9)
	seedOutboundBatch(t, pool, loc, battle, "LOT-BATTLE-001", &later, domain.BatchStatusAvailable, 5)
	normalBatch := seedOutboundBatch(t, pool, loc, normal, "LOT-NORMAL", &later, domain.BatchStatusAvailable, 50)

	mixed, err := outboundUC.CreateOrder(ctx, domain.CreateOutboundOrderCommand{
		Items: []domain.CreateOutboundItemInput{{ProductID: battle, QtyRequested: 3}, {ProductID: normal, QtyRequested: 20}},
	})
	if err != nil {
		t.Fatalf("CreateOrder: %v", err)
	}

	res, err := chaosUC.RunBattleTest(ctx)
	if err != nil {
		t.Fatalf("RunBattleTest: %v", err)
	}
	if res.InitialStock != 5 || res.Succeeded != 5 || res.RejectedConflict != 45 ||
		res.Oversell != 0 || res.Deadlocks != 0 || res.UnexpectedErrors != 0 || res.FinalAvailable != 0 {
		t.Fatalf("unexpected result: %+v", res)
	}

	var status string
	if err := pool.QueryRow(ctx, `SELECT status FROM inventory_batches WHERE id = $1`, held).Scan(&status); err != nil || status != "HOLD" {
		t.Fatalf("held batch = %q (%v), want HOLD", status, err)
	}

	// the order holding other products must still be there and still be able to release its stock
	if _, err := outboundUC.CancelOrder(ctx, mixed.Order.ID); err != nil {
		t.Fatalf("cancel mixed order after reset: %v", err)
	}
	for name, id := range map[string]uuid.UUID{"extra": extra, "normal": normalBatch} {
		var reserved int
		if err := pool.QueryRow(ctx, `SELECT qty_reserved FROM inventory_batches WHERE id = $1`, id).Scan(&reserved); err != nil || reserved != 0 {
			t.Fatalf("%s batch reserved = %d (%v), want 0", name, reserved, err)
		}
	}
}

func TestIdempotencyKeyWithOtherItemsAndHugeQuantities(t *testing.T) {
	pool := setupTestPostgres(t)
	ctx := context.Background()
	uc := usecase.NewOutboundUsecase(repository.NewPostgresTxManager(pool),
		repository.NewPostgresOutboundRepository(pool), infrastructure.NewMockCourierClient())
	loc := seedTestLocation(t, pool, "ZN-I-01", 100)
	prod := seedTestProduct(t, pool, "SKU-IDEM-01", "8997000000003")
	seedOutboundBatch(t, pool, loc, prod, "LOT-IDEM", nil, domain.BatchStatusAvailable, 50)

	key := "same-key"
	order := func(quantities ...int) (*domain.CreateOutboundOrderResult, error) {
		cmd := domain.CreateOutboundOrderCommand{IdempotencyKey: &key}
		for _, qty := range quantities {
			cmd.Items = append(cmd.Items, domain.CreateOutboundItemInput{ProductID: prod, QtyRequested: qty})
		}
		return uc.CreateOrder(ctx, cmd)
	}
	first, err := order(4)
	if err != nil {
		t.Fatalf("first order: %v", err)
	}
	// split lines of one product are the same request after normalization
	replay, err := order(1, 3)
	if err != nil || !replay.IdempotentReplay || replay.Order.ID != first.Order.ID {
		t.Fatalf("replay = %+v, %v, want the first order", replay, err)
	}
	_, err = order(5)
	if appErr, ok := domain.AsAppError(err); !ok || appErr.Code != domain.ErrCodeIdempotencyKeyReused {
		t.Fatalf("reused key err = %v, want IDEMPOTENCY_KEY_REUSED", err)
	}

	key = "huge"
	_, err = order(domain.MaxQuantity, domain.MaxQuantity)
	if appErr, ok := domain.AsAppError(err); !ok || appErr.Code != domain.ErrCodeValidationError {
		t.Fatalf("huge quantity err = %v, want VALIDATION_ERROR", err)
	}
}

func TestProductAvailabilityCountsOnlySellableStock(t *testing.T) {
	pool := setupTestPostgres(t)
	loc := seedTestLocation(t, pool, "ZN-P-01", 100)
	prod := seedTestProduct(t, pool, "SKU-AVAIL-01", "8997000000004")
	today := domain.TodayWIB(time.Now())
	expired := today.AddDate(0, 0, -1)
	seedOutboundBatch(t, pool, loc, prod, "LOT-OK", &today, domain.BatchStatusAvailable, 10)
	seedOutboundBatch(t, pool, loc, prod, "LOT-OLD", &expired, domain.BatchStatusAvailable, 20)
	seedOutboundBatch(t, pool, loc, prod, "LOT-HOLD", &today, domain.BatchStatusHold, 30)

	items, _, err := repository.NewPostgresCatalogRepository(pool).ListProducts(context.Background(),
		domain.ProductFilter{Pagination: domain.Pagination{Page: 1, Limit: 20}})
	if err != nil || len(items) != 1 {
		t.Fatalf("ListProducts = %v, %v", items, err)
	}
	if items[0].TotalAvailable != 10 {
		t.Fatalf("total_available = %d, want 10", items[0].TotalAvailable)
	}
}
