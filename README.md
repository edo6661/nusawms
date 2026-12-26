# NusaWMS — High-Concurrency Warehouse Management & Fulfillment Engine

NusaWMS is a portfolio-grade Warehouse Management System (`WH-JKT`) built with **Go 1.26**, **PostgreSQL 17**, **RabbitMQ 4**, and **React 19 + TypeScript**. It demonstrates deterministic FEFO inventory allocation under burst concurrency, transactional outbox/inbox event reliability, circuit-breaker resilience, and a zero-friction interactive **Visual Rack Map** & **Chaos Lab**.

**Live demo:** [wms.edawg.my.id](https://wms.edawg.my.id) (no login required, data resets daily)

## Two-Minute Tour

1. **Rack Map:** click bin `ZN-A-R01-B01` to see its batches, expiry dates, and stock ledger. Try **Put on HOLD** on a batch with reserved units: the app refuses and says why.
2. **Operations:** create an outbound order for 45 units of `SKU-MED-002`. Open it to see that the expired lot was skipped and the earliest valid lots were picked first. Then scan, dispatch, and get a tracking number.
3. **Chaos Lab:** fire 50 simultaneous orders at 5 units. Exactly 5 succeed, 45 are rejected, and nothing is oversold.
4. **Chaos Lab:** trigger a poison pill, watch it land in the dead-letter table, and replay it.

## Architecture

```mermaid
flowchart LR
  User["Browser (React 19 + Vite)"] --> Nginx["wms-frontend (Nginx :80)"]
  Nginx -->|"/api/*, /healthz, /readyz, /metrics"| API["wms-backend (Go / Chi :8080)"]
  API -->|"pgx/v5 + sqlc (FOR UPDATE / FOR NO KEY UPDATE)"| PG[("PostgreSQL 17 (Asia/Jakarta)")]
  API -->|"gobreaker/v2 (outside Tx)"| Courier["Mock CourierClient"]
  API -->|"Outbox Relay (SKIP LOCKED + Confirms)"| RMQ[("RabbitMQ 4 (wms.events + DLQ)")]
  RMQ -->|"Idempotent Inbox (processed_events)"| API
```

### Core Engineering Guarantees

- **Zero Oversell & Zero Deadlock:** Outbound FEFO allocations (`ORDER BY expiry_date ASC NULLS LAST, id ASC`) deduplicate and sort `product_id ASC` before acquiring `FOR UPDATE` locks; bin capacity guards lock `locations` with `FOR NO KEY UPDATE`.
- **Optimistic Cycle Count:** Physical opname (`PATCH /api/v1/inventory/batches/{id}/opname`) enforces `version` checks (`409 OPTIMISTIC_LOCK_CONFLICT`).
- **Event Reliability:** Transactional Outbox (`outbox_events`), RabbitMQ Publisher Confirms, Idempotent Inbox (`processed_events`), and DLQ Replay (`dead_letter_events`).
- **Resilience & Observability:** `sony/gobreaker/v2` circuit breaker outside DB transactions, 10s cooldown guards (`429 COOLDOWN_ACTIVE`), structured `slog` with `trace_id`, and Prometheus `/metrics`.

## Benchmark & Index Proof

### k6 Concurrency Load Test (`tests/k6/concurrency_test.js`)

Executed against the local stack (`40` max VUs: `25` VUs running 60 concurrent FEFO outbound allocations + `15` VUs running 30 concurrent capacity-guarded putaways):

| Metric | Result |
| :--- | :--- |
| **Checks Passed** | `183 / 183` (`100.00%`) |
| **FEFO Outbound (`SKU-FNB-001`, 5/req)** | `14` created (`201`), `46` `409 INSUFFICIENT_STOCK`, `0` oversell |
| **Capacity Putaway (`ZN-A-R01-B01`, 1/req)** | `8` created (`201`), `22` `409 LOCATION_CAPACITY_EXCEEDED`, `0` over-capacity |
| **Server Errors / Deadlocks** | `0` (`http_req_failed: 0.00%`) |
| **Latency (`http_req_duration`)** | `avg=920.32ms`, `med=557.14ms`, `p(95)=2.04s`, `max=2.51s` |
| **Throughput** | `30.71 req/s` (`93` requests in `3.0s`) |

### PostgreSQL `EXPLAIN (ANALYZE, BUFFERS)` — FEFO Composite Index

Querying `idx_inventory_batches_fefo` on `(product_id, status, expiry_date ASC NULLS LAST, id ASC)` (with `SET LOCAL enable_seqscan = off` to simulate multi-page production scale) eliminates sorting and scans the index directly:

```text
LockRows  (cost=0.14..8.29 rows=1 width=91) (actual time=0.420..0.448 rows=4 loops=1)
  Buffers: shared hit=6 read=1 dirtied=1
  ->  Index Scan using idx_inventory_batches_fefo on inventory_batches  (cost=0.14..8.28 rows=1 width=91) (actual time=0.305..0.327 rows=4 loops=1)
        Index Cond: ((product_id = 'fc6048ff-9abf-462a-99e1-55f01b40bf79'::uuid) AND ((status)::text = 'AVAILABLE'::text))
        Filter: (((qty_on_hand - qty_reserved) > 0) AND ((expiry_date IS NULL) OR (expiry_date >= ((now() AT TIME ZONE 'Asia/Jakarta'::text))::date)))
        Buffers: shared hit=2 read=1 dirtied=1
Planning Time: 2.082 ms
Execution Time: 0.604 ms
```

## API Reference (`/api/v1`)

| Domain | Method & Path | Purpose |
| :--- | :--- | :--- |
| **Health & Metrics** | `GET /healthz`, `GET /readyz`, `GET /metrics` | Liveness, DB+AMQP readiness, Prometheus metrics |
| **Catalog & Map** | `GET /api/v1/locations`, `GET /api/v1/locations/{id}/batches` | Rack occupancy, capacity/expiry alerts, bin batches |
| **Products & Ledger** | `GET /api/v1/products`, `GET /api/v1/inventory/summary`, `GET /api/v1/ledger` | SKU stock summary and append-only audit ledger |
| **Inventory** | `POST /api/v1/inventory/receive-putaway` | Capacity-locked inbound putaway |
| **Inventory** | `PATCH /api/v1/inventory/batches/{id}/opname` | Optimistic-locked cycle count (`version`) |
| **Inventory** | `PATCH /api/v1/inventory/batches/{id}/status` | Toggle batch `AVAILABLE` / `HOLD` |
| **Outbound** | `POST /api/v1/outbound/orders`, `GET /api/v1/outbound/orders`, `GET /api/v1/outbound/orders/{id}` | Idempotent FEFO allocation & order inspection |
| **Outbound** | `POST /api/v1/outbound/orders/{id}/pick`, `.../dispatch`, `.../cancel` | State machine transitions & outbox dispatch |
| **Chaos Lab** | `POST /api/v1/chaos/battle-test` | 50-vs-5 concurrency test on `SKU-BATTLE-001` (10s cooldown) |
| **Chaos Lab** | `GET /api/v1/chaos/circuit-breaker`, `.../mode`, `.../probe` | Inspect/toggle `HEALTHY`/`ERROR`/`DELAY_5S` (2m auto-revert) |
| **Chaos Lab** | `GET /api/v1/chaos/dlq`, `POST /api/v1/chaos/dlq/poison-pill`, `.../replay` | Inspect DLQ, inject poison pill (10s cooldown), 1-click replay |

## Architecture Decision Records

- [ADR 001: Pessimistic vs. Optimistic Locking Strategy](docs/adr/001-pessimistic-vs-optimistic-locking.md)
- [ADR 002: Transactional Outbox, Idempotent Inbox, and DLQ Replay](docs/adr/002-transactional-outbox-inbox-and-dlq-replay.md)
- [ADR 003: Resilience, Scaling Trade-offs, and In-Memory Cooldown vs. Redis](docs/adr/003-resilience-scaling-and-in-memory-vs-redis-tradeoffs.md)

## Local Quickstart

```bash
# 1. Start PostgreSQL 17 & RabbitMQ 4
cp .env.example .env
docker compose up -d --wait postgres rabbitmq

# 2. Create the tables (first run only)
docker compose exec -T postgres psql -U nusawms -d nusawms < backend/migrations/000001_init_schema.up.sql

# 3. Load the settings and demo data (dates relative to today), then start the Go API
set -a; . ./.env; set +a
cd backend
go run ./cmd/seed
go run ./cmd/api

# 4. Start React 19 frontend (in a second terminal)
cd frontend
npm ci
npm run dev
```

### Verification Commands

```bash
# Backend (Go + Testcontainers race suite)
cd backend && go vet ./... && go test -race -count=1 ./...

# Frontend (TypeScript, ESLint, ID/EN i18n parity, Vite build)
cd frontend && npm run typecheck && npm run lint && npm run i18n:check && npm run build

# Production Compose validation
docker compose -f deploy/docker-compose.prod.yml --env-file .env.prod.example config -q
```

## Screenshots

| Visual Rack Map (Light) | Visual Rack Map (Dark) |
| :---: | :---: |
| ![Rack Map Light](docs/screenshots/rack-map-light.png) | ![Rack Map Dark](docs/screenshots/rack-map-dark.png) |

| Operational Workflows | Chaos & Resilience Lab | Mobile Rack Map (`375px`) |
| :---: | :---: | :---: |
| ![Operations](docs/screenshots/operations.png) | ![Chaos Lab](docs/screenshots/chaos-lab.png) | ![Mobile Rack Map](docs/screenshots/mobile-rack-map.png) |

## License & Security

- **License:** [All Rights Reserved — Portfolio & Review Only](LICENSE)
- **Security Policy:** See [SECURITY.md](SECURITY.md)

