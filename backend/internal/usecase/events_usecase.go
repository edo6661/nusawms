package usecase

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"

	"github.com/google/uuid"
	"github.com/nusawms/wms-backend/internal/domain"
)

const outboundDispatchedConsumerName = "outbound_dispatched_consumer"

type EventUsecase struct {
	txMgr     domain.TxManager
	repo      domain.EventRepository
	publisher domain.EventPublisher
	logger    *slog.Logger
	metrics   domain.MetricsRecorder
}

func NewEventUsecase(
	txMgr domain.TxManager,
	repo domain.EventRepository,
	publisher domain.EventPublisher,
	logger *slog.Logger,
	metrics ...domain.MetricsRecorder,
) *EventUsecase {
	var m domain.MetricsRecorder
	if len(metrics) > 0 {
		m = metrics[0]
	}
	return &EventUsecase{
		txMgr:     txMgr,
		repo:      repo,
		publisher: publisher,
		logger:    logger,
		metrics:   m,
	}
}

func (u *EventUsecase) ProcessOutboxBatch(ctx context.Context, batchSize, maxRetries int) (int, error) {
	if u.publisher == nil {
		return 0, nil
	}
	if batchSize <= 0 {
		batchSize = 20
	}
	if maxRetries <= 0 {
		maxRetries = 5
	}

	published := 0
	var outage error
	err := u.txMgr.WithinTransaction(ctx, func(txCtx context.Context) error {
		events, err := u.repo.ClaimPendingOutboxEvents(txCtx, batchSize)
		if err != nil {
			return err
		}
		for _, ev := range events {
			traceID := extractTraceID(ev.Payload, domain.TraceIDFromContext(ctx))
			if pubErr := u.publisher.Publish(txCtx, ev, traceID); pubErr != nil {
				if errors.Is(pubErr, domain.ErrBrokerUnavailable) {
					// keep the backlog PENDING without spending retries, a later poll resumes in order
					outage = pubErr
					return nil
				}
				if u.logger != nil {
					u.logger.Warn("outbox publish failed",
						slog.String("event_id", ev.ID.String()),
						slog.String("event_type", string(ev.EventType)),
						slog.String("trace_id", traceID),
						slog.Any("error", pubErr),
					)
				}
				if recErr := u.repo.RecordOutboxEventFailure(txCtx, ev.ID, maxRetries); recErr != nil {
					return recErr
				}
				continue
			}

			if err := u.repo.MarkOutboxEventPublished(txCtx, ev.ID); err != nil {
				return err
			}
			published++
		}
		return nil
	})
	if err == nil {
		err = outage
	}
	return published, err
}

func (u *EventUsecase) HandleInboxMessage(
	ctx context.Context,
	eventID uuid.UUID,
	routingKey string,
	payload json.RawMessage,
) error {
	var body map[string]any
	if err := json.Unmarshal(payload, &body); err != nil {
		return fmt.Errorf("malformed json payload: %w", err)
	}
	if poison, ok := body["poison"].(bool); ok && poison {
		reason, _ := body["reason"].(string)
		if reason == "" {
			reason = "simulated_malformed_payload"
		}
		return fmt.Errorf("poison pill rejected (%s): %s", routingKey, reason)
	}

	return u.txMgr.WithinTransaction(ctx, func(txCtx context.Context) error {
		inserted, err := u.repo.InsertProcessedEvent(txCtx, eventID, outboundDispatchedConsumerName)
		if err != nil {
			return err
		}
		if !inserted && u.logger != nil {
			u.logger.Info("duplicate inbox event skipped",
				slog.String("event_id", eventID.String()),
				slog.String("routing_key", routingKey),
				slog.String("trace_id", domain.TraceIDFromContext(ctx)),
			)
		}
		return nil
	})
}

func (u *EventUsecase) HandleDLQMessage(
	ctx context.Context,
	originalEventID uuid.UUID,
	routingKey string,
	payload json.RawMessage,
	errorReason string,
) (domain.DeadLetterEvent, error) {
	if errorReason == "" {
		errorReason = "max retries exceeded"
	}
	if !json.Valid(payload) {
		payload = json.RawMessage(`{"raw_invalid_json":true}`)
	}
	ev, err := u.repo.InsertDeadLetterEvent(ctx, originalEventID, routingKey, payload, errorReason)
	if err != nil {
		return domain.DeadLetterEvent{}, err
	}
	if u.metrics != nil {
		u.metrics.IncDLQEvent()
	}
	return ev, nil
}

func (u *EventUsecase) ListDLQ(ctx context.Context, filter domain.DeadLetterFilter) ([]domain.DeadLetterEvent, int64, error) {
	return u.repo.ListDeadLetterEvents(ctx, filter)
}

func (u *EventUsecase) InjectPoisonPill(ctx context.Context) (domain.PoisonPillAccepted, error) {
	aggID := uuid.New()
	traceID := domain.TraceIDFromContext(ctx)
	if traceID == "" {
		traceID = aggID.String()
	}

	payload, err := json.Marshal(map[string]any{
		"poison":   true,
		"reason":   "simulated_malformed_payload",
		"trace_id": traceID,
	})
	if err != nil {
		return domain.PoisonPillAccepted{}, err
	}

	outboxID, err := u.repo.InsertOutboxEvent(ctx, "CHAOS_DLQ", aggID, domain.OutboxEventTypeChaosPoisonPill, payload)
	if err != nil {
		return domain.PoisonPillAccepted{}, err
	}

	return domain.PoisonPillAccepted{
		EventID:   outboxID,
		EventType: domain.OutboxEventTypeChaosPoisonPill,
		Status:    "QUEUED",
	}, nil
}

func (u *EventUsecase) ReplayDLQ(ctx context.Context, dlqID uuid.UUID) (domain.ReplayDLQResult, error) {
	var result domain.ReplayDLQResult

	err := u.txMgr.WithinTransaction(ctx, func(txCtx context.Context) error {
		ev, err := u.repo.GetDeadLetterEventForUpdate(txCtx, dlqID)
		if err != nil {
			return err
		}

		if ev.Status != domain.DeadLetterEventStatusPendingReplay {
			return domain.NewInvalidStateTransitionError(
				"dead_letter_event",
				string(ev.Status),
				string(domain.DeadLetterEventStatusReplayed),
				"dead letter event is not in PENDING_REPLAY state",
			)
		}

		sanitized := map[string]any{}
		_ = json.Unmarshal(ev.Payload, &sanitized)
		sanitized["poison"] = false
		sanitized["replayed_from_dlq_id"] = ev.ID.String()
		if tid, ok := sanitized["trace_id"].(string); !ok || tid == "" {
			if ctxTID := domain.TraceIDFromContext(ctx); ctxTID != "" {
				sanitized["trace_id"] = ctxTID
			}
		}

		sanitizedBytes, err := json.Marshal(sanitized)
		if err != nil {
			return err
		}

		updatedDLQ, err := u.repo.MarkDeadLetterEventReplayed(txCtx, dlqID)
		if err != nil {
			return err
		}

		eventType := domain.OutboxEventType(ev.RoutingKey)
		if eventType != domain.OutboxEventTypeOutboundDispatched && eventType != domain.OutboxEventTypeChaosPoisonPill {
			eventType = domain.OutboxEventTypeOutboundDispatched
		}

		replayOutboxID, err := u.repo.InsertOutboxEvent(txCtx, "CHAOS_DLQ", ev.ID, eventType, sanitizedBytes)
		if err != nil {
			return err
		}

		result = domain.ReplayDLQResult{
			DLQEvent:       updatedDLQ,
			ReplayOutboxID: replayOutboxID,
		}
		return nil
	})
	if err != nil {
		return domain.ReplayDLQResult{}, err
	}
	return result, nil
}

func extractTraceID(payload json.RawMessage, fallback string) string {
	var body map[string]any
	if err := json.Unmarshal(payload, &body); err == nil {
		if tid, ok := body["trace_id"].(string); ok && tid != "" {
			return tid
		}
	}
	return fallback
}
