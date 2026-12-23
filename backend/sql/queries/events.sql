-- name: ClaimPendingOutboxEvents :many
SELECT id, aggregate_type, aggregate_id, event_type, payload, status, retry_count, created_at, published_at
FROM outbox_events
WHERE status = 'PENDING'
ORDER BY created_at ASC, id ASC
LIMIT $1
FOR UPDATE SKIP LOCKED;

-- name: MarkOutboxEventPublished :exec
UPDATE outbox_events
SET status = 'PUBLISHED',
    published_at = NOW()
WHERE id = $1;

-- name: RecordOutboxEventFailure :exec
UPDATE outbox_events
SET retry_count = retry_count + 1,
    status = CASE WHEN retry_count + 1 >= $2 THEN 'FAILED' ELSE 'PENDING' END
WHERE id = $1;

-- name: InsertProcessedEvent :execrows
INSERT INTO processed_events (event_id, consumer_name)
VALUES ($1, $2)
ON CONFLICT (event_id) DO NOTHING;

-- name: InsertDeadLetterEvent :one
INSERT INTO dead_letter_events (original_event_id, routing_key, payload, error_reason, status)
VALUES ($1, $2, $3, $4, 'PENDING_REPLAY')
RETURNING id, original_event_id, routing_key, payload, error_reason, status, failed_at, replayed_at;

-- name: ListDeadLetterEvents :many
SELECT id, original_event_id, routing_key, payload, error_reason, status, failed_at, replayed_at
FROM dead_letter_events
WHERE (sqlc.narg('status')::varchar IS NULL OR status = sqlc.narg('status')::varchar)
ORDER BY failed_at DESC, id DESC
LIMIT $1 OFFSET $2;

-- name: CountDeadLetterEvents :one
SELECT COUNT(*)::bigint AS total
FROM dead_letter_events
WHERE (sqlc.narg('status')::varchar IS NULL OR status = sqlc.narg('status')::varchar);

-- name: GetDeadLetterEventForUpdate :one
SELECT id, original_event_id, routing_key, payload, error_reason, status, failed_at, replayed_at
FROM dead_letter_events
WHERE id = $1
FOR UPDATE;

-- name: MarkDeadLetterEventReplayed :one
UPDATE dead_letter_events
SET status = 'REPLAYED',
    replayed_at = NOW()
WHERE id = $1
RETURNING id, original_event_id, routing_key, payload, error_reason, status, failed_at, replayed_at;
