package repository

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nusawms/wms-backend/internal/domain"
	"github.com/nusawms/wms-backend/internal/repository/sqlcgen"
)

type PostgresEventRepository struct {
	pool *pgxpool.Pool
}

func NewPostgresEventRepository(pool *pgxpool.Pool) *PostgresEventRepository {
	return &PostgresEventRepository{pool: pool}
}

func (r *PostgresEventRepository) queries(ctx context.Context) *sqlcgen.Queries {
	return getQuerier(ctx, r.pool)
}

func (r *PostgresEventRepository) ClaimPendingOutboxEvents(ctx context.Context, limit int) ([]domain.OutboxEvent, error) {
	rows, err := r.queries(ctx).ClaimPendingOutboxEvents(ctx, int32(limit))
	if err != nil {
		return nil, err
	}
	res := make([]domain.OutboxEvent, 0, len(rows))
	for _, row := range rows {
		var pubAt *time.Time
		if row.PublishedAt.Valid {
			t := row.PublishedAt.Time
			pubAt = &t
		}
		res = append(res, domain.OutboxEvent{
			ID:            row.ID,
			AggregateType: row.AggregateType,
			AggregateID:   row.AggregateID,
			EventType:     domain.OutboxEventType(row.EventType),
			Payload:       json.RawMessage(row.Payload),
			Status:        domain.OutboxEventStatus(row.Status),
			RetryCount:    int(row.RetryCount),
			CreatedAt:     row.CreatedAt.Time,
			PublishedAt:   pubAt,
		})
	}
	return res, nil
}

func (r *PostgresEventRepository) MarkOutboxEventPublished(ctx context.Context, id uuid.UUID) error {
	return r.queries(ctx).MarkOutboxEventPublished(ctx, id)
}

func (r *PostgresEventRepository) RecordOutboxEventFailure(ctx context.Context, id uuid.UUID, maxRetries int) error {
	return r.queries(ctx).RecordOutboxEventFailure(ctx, sqlcgen.RecordOutboxEventFailureParams{
		ID:         id,
		RetryCount: int32(maxRetries),
	})
}

func (r *PostgresEventRepository) InsertOutboxEvent(
	ctx context.Context,
	aggregateType string,
	aggregateID uuid.UUID,
	eventType domain.OutboxEventType,
	payload json.RawMessage,
) (uuid.UUID, error) {
	return r.queries(ctx).InsertOutboxEvent(ctx, sqlcgen.InsertOutboxEventParams{
		AggregateType: aggregateType,
		AggregateID:   aggregateID,
		EventType:     string(eventType),
		Payload:       payload,
	})
}

func (r *PostgresEventRepository) InsertProcessedEvent(ctx context.Context, eventID uuid.UUID, consumerName string) (bool, error) {
	rows, err := r.queries(ctx).InsertProcessedEvent(ctx, sqlcgen.InsertProcessedEventParams{
		EventID:      eventID,
		ConsumerName: consumerName,
	})
	if err != nil {
		return false, err
	}
	return rows > 0, nil
}

func (r *PostgresEventRepository) InsertDeadLetterEvent(
	ctx context.Context,
	originalEventID uuid.UUID,
	routingKey string,
	payload json.RawMessage,
	errorReason string,
) (domain.DeadLetterEvent, error) {
	row, err := r.queries(ctx).InsertDeadLetterEvent(ctx, sqlcgen.InsertDeadLetterEventParams{
		OriginalEventID: originalEventID,
		RoutingKey:      routingKey,
		Payload:         payload,
		ErrorReason:     errorReason,
	})
	if err != nil {
		return domain.DeadLetterEvent{}, err
	}
	return mapDeadLetterEvent(row), nil
}

func (r *PostgresEventRepository) ListDeadLetterEvents(ctx context.Context, filter domain.DeadLetterFilter) ([]domain.DeadLetterEvent, int64, error) {
	var statusArg pgtype.Text
	if filter.Status != nil {
		statusArg = pgtype.Text{String: string(*filter.Status), Valid: true}
	}

	q := r.queries(ctx)
	total, err := q.CountDeadLetterEvents(ctx, statusArg)
	if err != nil {
		return nil, 0, err
	}

	offset := (filter.Page - 1) * filter.Limit
	rows, err := q.ListDeadLetterEvents(ctx, sqlcgen.ListDeadLetterEventsParams{
		Status: statusArg,
		Limit:  int32(filter.Limit),
		Offset: int32(offset),
	})
	if err != nil {
		return nil, 0, err
	}

	items := make([]domain.DeadLetterEvent, 0, len(rows))
	for _, row := range rows {
		items = append(items, mapDeadLetterEvent(row))
	}
	return items, total, nil
}

func (r *PostgresEventRepository) GetDeadLetterEventForUpdate(ctx context.Context, id uuid.UUID) (domain.DeadLetterEvent, error) {
	row, err := r.queries(ctx).GetDeadLetterEventForUpdate(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.DeadLetterEvent{}, domain.NewNotFoundError("dead_letter_event", id.String())
		}
		return domain.DeadLetterEvent{}, err
	}
	return mapDeadLetterEvent(row), nil
}

func (r *PostgresEventRepository) MarkDeadLetterEventReplayed(ctx context.Context, id uuid.UUID) (domain.DeadLetterEvent, error) {
	row, err := r.queries(ctx).MarkDeadLetterEventReplayed(ctx, id)
	if err != nil {
		return domain.DeadLetterEvent{}, err
	}
	return mapDeadLetterEvent(row), nil
}

func mapDeadLetterEvent(row sqlcgen.DeadLetterEvent) domain.DeadLetterEvent {
	var replayedAt *time.Time
	if row.ReplayedAt.Valid {
		t := row.ReplayedAt.Time
		replayedAt = &t
	}
	return domain.DeadLetterEvent{
		ID:              row.ID,
		OriginalEventID: row.OriginalEventID,
		RoutingKey:      row.RoutingKey,
		Payload:         json.RawMessage(row.Payload),
		ErrorReason:     row.ErrorReason,
		Status:          domain.DeadLetterEventStatus(row.Status),
		FailedAt:        row.FailedAt.Time,
		ReplayedAt:      replayedAt,
	}
}
