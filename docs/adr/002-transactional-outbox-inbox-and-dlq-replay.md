# ADR 002: Transactional Outbox, Idempotent Inbox, and DLQ Replay

- **Status:** Accepted
- **Date:** 2026-12-24
- **Scope:** Reliable event publishing (`outbox_events`), RabbitMQ delivery, idempotent consumption (`processed_events`), and DLQ recovery (`dead_letter_events`)

## Context

When an outbound order transitions to `DISPATCHED` (`POST /api/v1/outbound/orders/{id}/dispatch`), NusaWMS must commit the database state change (`outbound_orders`, `outbound_allocations`, `inventory_batches`, `stock_ledger`) and emit an `outbound.dispatched` domain event to RabbitMQ. Publishing directly to AMQP inside or after a database transaction risks dual-write inconsistency (DB committed without broker message, or message published for a rolled-back transaction).

## Decision

We implement the **Transactional Outbox + Idempotent Inbox + Dead-Letter Queue (DLQ) Replay** pattern:

1. **Transactional Outbox (`outbox_events`):**
   - `DispatchOrder` writes the `outbound.dispatched` event row into `outbox_events` (`status = 'PENDING'`) inside the same `TxManager.WithinTransaction` boundary as the inventory and order state mutations.
   - An asynchronous background relay polls `PENDING` rows using `FOR UPDATE SKIP LOCKED`, publishes to the RabbitMQ `wms.events` topic exchange with **Publisher Confirms** enabled, and marks rows `PUBLISHED` (or `FAILED` after repeated broker rejections).
   - The relay publishes while it holds the claimed outbox rows. Those locks touch only `outbox_events` (never stock or orders), other relays skip them, and dialing, opening a channel, and publishing are each bounded to 5 seconds. Publishing first and marking later would instead need a lease column and a recovery sweep.
   - A lost broker is not a rejection: the batch stops, events stay `PENDING` with no retry spent, the relay tries again every few seconds, and both consumers reconnect with backoff (0.5s up to 10s). `/readyz` reports the connection and consumers actually in use.
2. **Idempotent Inbox (`processed_events`):**
   - Consumers record `event_id` in `processed_events` (`PRIMARY KEY (event_id)`) within their processing transaction so redelivered AMQP messages are safely deduplicated.
3. **DLQ Persistence & 1-Click Replay (`dead_letter_events`):**
   - Unprocessable messages (demonstrated via `POST /api/v1/chaos/dlq/poison-pill`) are routed to `wms.dlq` and persisted in `dead_letter_events` (`PENDING_REPLAY`, `REPLAYED`, `DISCARDED`).
   - Operators can inspect the raw JSON payload and trigger `POST /api/v1/chaos/dlq/{id}/replay` to re-queue and mark the event `REPLAYED`.
4. **Production Extension Note — Reservation TTL:**
   - NusaWMS intentionally omits a background Reservation TTL worker in the demo scope. In production, a scheduled sweeper can query `outbound_orders` in `ALLOCATED` state older than a configurable TTL and invoke the existing `CancelOrder` use case to release `qty_reserved` back to `qty_available` without altering the core state machine.

## Verification

- Integration tests using `testcontainers-go` (real PostgreSQL 17 + RabbitMQ 4) verify atomic outbox insertion, Publisher Confirms delivery, `processed_events` deduplication, and `dead_letter_events` persistence + replay, and recovery after a broker outage, under `go test -race -count=1 ./...`.

## Consequences

- **Pros:** At-least-once broker delivery with effectively-once consumer semantics, no AMQP I/O inside stock or order transactions, and full operator visibility into failed events.
- **Cons:** Introduces slight asynchronous publish lag (polling interval) and requires maintaining the `outbox_events` / `processed_events` tables.
