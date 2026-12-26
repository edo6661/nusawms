package usecase_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/nusawms/wms-backend/internal/domain"
	"github.com/nusawms/wms-backend/internal/infrastructure"
	"github.com/nusawms/wms-backend/internal/repository"
	"github.com/nusawms/wms-backend/internal/usecase"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
)

func setupTestRabbitMQ(t *testing.T) string {
	t.Helper()
	url, _ := startTestRabbitMQ(t)
	return url
}

func startTestRabbitMQ(t *testing.T) (string, testcontainers.Container) {
	t.Helper()

	ctx := context.Background()
	container, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: testcontainers.ContainerRequest{
			Image:        "rabbitmq:4-alpine",
			ExposedPorts: []string{"5672/tcp"},
			WaitingFor: wait.ForLog("Server startup complete").
				WithStartupTimeout(60 * time.Second),
		},
		Started: true,
	})
	if err != nil {
		t.Fatalf("start rabbitmq testcontainer: %v", err)
	}
	t.Cleanup(func() {
		_ = container.Terminate(context.Background())
	})

	host, err := container.Host(ctx)
	if err != nil {
		t.Fatalf("rabbitmq host: %v", err)
	}
	port, err := container.MappedPort(ctx, "5672/tcp")
	if err != nil {
		t.Fatalf("rabbitmq port: %v", err)
	}

	return fmt.Sprintf("amqp://guest:guest@%s:%s/", host, port.Port()), container
}

func waitUntil(t *testing.T, timeout time.Duration, check func() (bool, error)) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		ok, err := check()
		if err != nil {
			t.Fatalf("waitUntil check error: %v", err)
		}
		if ok {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("timed out after %s waiting for condition", timeout)
}

func TestOutboxRabbitMQInboxAndDLQIntegration(t *testing.T) {
	pool := setupTestPostgres(t)
	rmqURL := setupTestRabbitMQ(t)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	rmqClient, err := infrastructure.NewRabbitMQClient(rmqURL, logger)
	if err != nil {
		t.Fatalf("NewRabbitMQClient: %v", err)
	}
	t.Cleanup(func() {
		_ = rmqClient.Close()
	})

	txMgr := repository.NewPostgresTxManager(pool)
	eventRepo := repository.NewPostgresEventRepository(pool)
	eventsUC := usecase.NewEventUsecase(txMgr, eventRepo, rmqClient, logger)

	outboundRepo := repository.NewPostgresOutboundRepository(pool)
	courier := infrastructure.NewMockCourierClient()
	outboundUC := usecase.NewOutboundUsecase(txMgr, outboundRepo, courier)

	workerCtx, cancelWorkers := context.WithCancel(context.Background())
	var wg sync.WaitGroup

	wg.Add(3)
	go func() {
		defer wg.Done()
		rmqClient.RunOutboxPoller(workerCtx, eventsUC, 100*time.Millisecond, 20, 5)
	}()
	go func() {
		defer wg.Done()
		if err := rmqClient.RunInboxConsumer(workerCtx, eventsUC, 3, 25*time.Millisecond); err != nil {
			t.Errorf("RunInboxConsumer: %v", err)
		}
	}()
	go func() {
		defer wg.Done()
		if err := rmqClient.RunDLQConsumer(workerCtx, eventsUC); err != nil {
			t.Errorf("RunDLQConsumer: %v", err)
		}
	}()

	t.Cleanup(func() {
		cancelWorkers()
		wg.Wait()
	})

	t.Run("Dispatch_Outbox_PublishConfirm_Inbox_And_DuplicateDedupe", func(t *testing.T) {
		ctx := domain.WithTraceID(context.Background(), "4bf92f3577b34da6a3ce929d0e0e4736")
		locID := seedTestLocation(t, pool, "ZN-E-01", 100)
		prodID := seedTestProduct(t, pool, "SKU-EVT-01", "8999000000001")
		exp := domain.TodayWIB(time.Now()).AddDate(0, 0, 30)
		seedOutboundBatch(t, pool, locID, prodID, "LOT-EVT-1", &exp, domain.BatchStatusAvailable, 20)

		created, err := outboundUC.CreateOrder(ctx, domain.CreateOutboundOrderCommand{
			Items: []domain.CreateOutboundItemInput{{ProductID: prodID, QtyRequested: 5}},
		})
		if err != nil {
			t.Fatalf("CreateOrder: %v", err)
		}
		if _, err := outboundUC.PickOrder(ctx, created.Order.ID); err != nil {
			t.Fatalf("PickOrder: %v", err)
		}
		if _, err := outboundUC.DispatchOrder(ctx, created.Order.ID); err != nil {
			t.Fatalf("DispatchOrder: %v", err)
		}

		var outboxID uuid.UUID
		var outboxPayload json.RawMessage
		waitUntil(t, 10*time.Second, func() (bool, error) {
			var status string
			var pubAt *time.Time
			err := pool.QueryRow(ctx, `
				SELECT id, status, published_at, payload
				FROM outbox_events
				WHERE aggregate_id = $1 AND event_type = 'outbound.dispatched'
			`, created.Order.ID).Scan(&outboxID, &status, &pubAt, &outboxPayload)
			if err != nil {
				return false, err
			}
			return status == string(domain.OutboxEventStatusPublished) && pubAt != nil, nil
		})

		waitUntil(t, 10*time.Second, func() (bool, error) {
			var count int
			err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM processed_events WHERE event_id = $1`, outboxID).Scan(&count)
			return count == 1, err
		})

		// Re-publish the exact same eventID to verify Inbox idempotency skips duplicates cleanly.
		dupEvent := domain.OutboxEvent{
			ID:        outboxID,
			EventType: domain.OutboxEventTypeOutboundDispatched,
			Payload:   outboxPayload,
		}
		if err := rmqClient.Publish(ctx, dupEvent, "4bf92f3577b34da6a3ce929d0e0e4736"); err != nil {
			t.Fatalf("Publish duplicate: %v", err)
		}

		time.Sleep(300 * time.Millisecond)
		var processedCount int
		if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM processed_events WHERE event_id = $1`, outboxID).Scan(&processedCount); err != nil {
			t.Fatalf("count processed_events: %v", err)
		}
		if processedCount != 1 {
			t.Fatalf("processedCount = %d, want 1", processedCount)
		}
	})

	t.Run("PoisonPill_DLQ_Replay_And_ErrorGuards", func(t *testing.T) {
		ctx := domain.WithTraceID(context.Background(), "abcdef1234567890abcdef1234567890")
		accepted, err := eventsUC.InjectPoisonPill(ctx)
		if err != nil {
			t.Fatalf("InjectPoisonPill: %v", err)
		}
		if accepted.Status != "QUEUED" || accepted.EventType != domain.OutboxEventTypeChaosPoisonPill {
			t.Fatalf("unexpected PoisonPillAccepted: %+v", accepted)
		}

		var dlqID uuid.UUID
		waitUntil(t, 15*time.Second, func() (bool, error) {
			var status, routingKey, errReason string
			err := pool.QueryRow(ctx, `
				SELECT id, status, routing_key, error_reason
				FROM dead_letter_events
				WHERE original_event_id = $1
			`, accepted.EventID).Scan(&dlqID, &status, &routingKey, &errReason)
			if err != nil {
				return false, nil
			}
			return status == string(domain.DeadLetterEventStatusPendingReplay) &&
				routingKey == string(domain.OutboxEventTypeChaosPoisonPill) &&
				errReason != "", nil
		})

		pendingStatus := domain.DeadLetterEventStatusPendingReplay
		list, total, err := eventsUC.ListDLQ(ctx, domain.DeadLetterFilter{
			Status: &pendingStatus,
			Page:   1,
			Limit:  20,
		})
		if err != nil {
			t.Fatalf("ListDLQ: %v", err)
		}
		if total < 1 || len(list) < 1 {
			t.Fatalf("expected at least 1 PENDING_REPLAY DLQ event, got total=%d len=%d", total, len(list))
		}

		replayRes, err := eventsUC.ReplayDLQ(ctx, dlqID)
		if err != nil {
			t.Fatalf("ReplayDLQ: %v", err)
		}
		if replayRes.DLQEvent.Status != domain.DeadLetterEventStatusReplayed || replayRes.DLQEvent.ReplayedAt == nil {
			t.Fatalf("unexpected replay status: %+v", replayRes.DLQEvent)
		}

		waitUntil(t, 10*time.Second, func() (bool, error) {
			var count int
			err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM processed_events WHERE event_id = $1`, replayRes.ReplayOutboxID).Scan(&count)
			return count == 1, err
		})

		// Double replay must return 409 INVALID_STATE_TRANSITION.
		_, err = eventsUC.ReplayDLQ(ctx, dlqID)
		appErr, ok := domain.AsAppError(err)
		if !ok || appErr.Code != domain.ErrCodeInvalidStateTransition {
			t.Fatalf("double replay err = %v, want INVALID_STATE_TRANSITION", err)
		}

		// Unknown DLQ ID must return 404 NOT_FOUND.
		_, err = eventsUC.ReplayDLQ(ctx, uuid.New())
		appErr, ok = domain.AsAppError(err)
		if !ok || appErr.Code != domain.ErrCodeNotFound {
			t.Fatalf("unknown replay err = %v, want NOT_FOUND", err)
		}
	})
}
