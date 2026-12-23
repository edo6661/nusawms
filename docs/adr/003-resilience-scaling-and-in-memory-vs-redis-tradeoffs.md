# ADR 003: Resilience, Scaling Trade-offs, and In-Memory Cooldown vs. Redis

- **Status:** Accepted
- **Date:** 2026-12-24
- **Scope:** Circuit Breaker (`sony/gobreaker/v2`), Chaos Cooldown Guards, `stock_ledger` growth, and 4-container homeserver RAM budget

## Context

NusaWMS integrates with an external `CourierClient` during order dispatch and exposes a public **Chaos Lab** (`50-vs-5` Battle Test, Poison Pill injection, and Courier Fault/Delay simulation). Because the application is deployed as a zero-login public demo on a resource-constrained homeserver, we must prevent cascading thread/connection exhaustion, protect public endpoints from abuse, and stay within a strict memory envelope.

## Decision

1. **Circuit Breaker Outside `WithinTransaction` (`sony/gobreaker/v2`):**
   - `CourierClient` calls (`CreateShipment` on dispatch, `ProbeCourier` in Chaos Lab) are wrapped in `sony/gobreaker/v2` (`CLOSED` -> `OPEN` -> `HALF_OPEN`) and executed **strictly outside** `TxManager.WithinTransaction`.
   - When the simulated courier enters `ERROR` or `DELAY_5S` mode, the breaker trips to `OPEN` and fails fast with `503 COURIER_UNAVAILABLE` without holding PostgreSQL row locks or exhausting `pgxpool` connections.
   - Chaos fault/delay modes automatically revert to `HEALTHY` after **2 minutes** so the public demo self-heals.
2. **In-Memory 10-Second Cooldown Guard vs. Redis:**
   - `POST /api/v1/chaos/battle-test` and `POST /api/v1/chaos/dlq/poison-pill` are protected by an in-memory mutex-guarded 10-second cooldown (`429 COOLDOWN_ACTIVE` with `retry_after_seconds`).
   - **Trade-off:** For a single-instance deployment, an in-memory cooldown avoids adding a Redis container, saving RAM and operational complexity. When scaling horizontally to multiple backend replicas, the cooldown guard interface can be swapped to Redis `SET key 1 NX PX 10000` with zero changes to HTTP handlers or use cases.
3. **`stock_ledger` Partitioning Path:**
   - `stock_ledger` is strictly append-only and indexed on `(product_id, created_at DESC)`, `(location_id, created_at DESC)`, and `(created_at DESC)`. For high-volume multi-year production deployments, `stock_ledger` can be migrated to PostgreSQL native `PARTITION BY RANGE (created_at)` (monthly partitions) so old audit partitions can be archived or dropped without `VACUUM` bloat.
4. **4-Container Homeserver Memory Budget (`832 MiB` Total):**
   - `deploy/docker-compose.prod.yml` enforces explicit `mem_limit` caps:
     - `wms-backend`: `128m` (static Go binary on Alpine)
     - `wms-frontend`: `64m` (Nginx serving static Vite build + reverse proxy)
     - `postgres`: `256m` (`postgres:17-alpine`, `TZ=Asia/Jakarta`)
     - `rabbitmq`: `384m` (`rabbitmq:4-alpine`, Management Plugin disabled via `deploy/rabbitmq/rabbitmq.conf`)

## Consequences

- **Pros:** Predictable `< 1 GiB` memory footprint, zero DB lock holding during downstream outages, and self-healing public Chaos Lab.
- **Cons:** In-memory cooldown state is per-process and resets on container restart (acceptable for single-node demo; documented Redis swap path for multi-replica clusters).
