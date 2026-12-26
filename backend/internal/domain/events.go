package domain

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
)

// ErrBrokerUnavailable marks a publish that failed because of an outage, not because of the event itself
var ErrBrokerUnavailable = errors.New("message broker unavailable")

type OutboxEvent struct {
	ID            uuid.UUID
	AggregateType string
	AggregateID   uuid.UUID
	EventType     OutboxEventType
	Payload       json.RawMessage
	Status        OutboxEventStatus
	RetryCount    int
	CreatedAt     time.Time
	PublishedAt   *time.Time
}

type DeadLetterEvent struct {
	ID              uuid.UUID             `json:"id"`
	OriginalEventID uuid.UUID             `json:"original_event_id"`
	RoutingKey      string                `json:"routing_key"`
	Payload         json.RawMessage       `json:"payload"`
	ErrorReason     string                `json:"error_reason"`
	Status          DeadLetterEventStatus `json:"status"`
	FailedAt        time.Time             `json:"failed_at"`
	ReplayedAt      *time.Time            `json:"replayed_at"`
}

type DeadLetterFilter struct {
	Status *DeadLetterEventStatus
	Page   int
	Limit  int
}

type PoisonPillAccepted struct {
	EventID   uuid.UUID       `json:"event_id"`
	EventType OutboxEventType `json:"event_type"`
	Status    string          `json:"status"`
}

type ReplayDLQResult struct {
	DLQEvent       DeadLetterEvent `json:"dlq_event"`
	ReplayOutboxID uuid.UUID       `json:"replay_outbox_id"`
}

type EventRepository interface {
	ClaimPendingOutboxEvents(ctx context.Context, limit int) ([]OutboxEvent, error)
	MarkOutboxEventPublished(ctx context.Context, id uuid.UUID) error
	RecordOutboxEventFailure(ctx context.Context, id uuid.UUID, maxRetries int) error
	InsertOutboxEvent(ctx context.Context, aggregateType string, aggregateID uuid.UUID, eventType OutboxEventType, payload json.RawMessage) (uuid.UUID, error)
	InsertProcessedEvent(ctx context.Context, eventID uuid.UUID, consumerName string) (bool, error)
	InsertDeadLetterEvent(ctx context.Context, originalEventID uuid.UUID, routingKey string, payload json.RawMessage, errorReason string) (DeadLetterEvent, error)
	ListDeadLetterEvents(ctx context.Context, filter DeadLetterFilter) ([]DeadLetterEvent, int64, error)
	GetDeadLetterEventForUpdate(ctx context.Context, id uuid.UUID) (DeadLetterEvent, error)
	MarkDeadLetterEventReplayed(ctx context.Context, id uuid.UUID) (DeadLetterEvent, error)
}

type EventPublisher interface {
	Publish(ctx context.Context, event OutboxEvent, traceID string) error
}
