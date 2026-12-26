# ADR 001: Pessimistic vs. Optimistic Locking Strategy

- **Status:** Accepted
- **Date:** 2026-12-24
- **Scope:** Inventory mutations (`inventory_batches`, `locations`), FEFO outbound allocation, and Cycle Count (Opname)

## Context

NusaWMS handles two distinct concurrency patterns against the same `inventory_batches` and `locations` tables:

1. **Automated High-Contention Mutations:** Concurrent outbound order allocations (`POST /api/v1/outbound/orders`) competing for the same SKU's earliest-expiring stock (FEFO), and concurrent putaways (`POST /api/v1/inventory/receive-putaway`) competing for a bin's `max_capacity`.
2. **Human-Interactive Stock Adjustments:** Warehouse operators performing physical cycle counts (`PATCH /api/v1/inventory/batches/{id}/opname`) after reading stale UI state.

Using a single locking strategy for both patterns either causes silent lost updates on human edits or excessive client-side retry storms under automated contention.

## Decision

We apply **pessimistic row-level locking** for automated high-contention mutations and **optimistic version locking** for human-interactive cycle counts:

1. **FEFO Outbound Allocation (`FOR UPDATE` + Deterministic Lock Ordering):**
   - Before acquiring row locks, `outbound_items` are deduplicated and sorted by `product_id ASC` to guarantee a global lock-acquisition order and prevent PostgreSQL `40P01` deadlocks across multi-SKU orders.
   - Eligible batches are locked in FEFO order using `idx_inventory_batches_fefo` on `(product_id, status, expiry_date ASC NULLS LAST, id ASC)`:
     ```sql
     SELECT id, location_id, product_id, batch_no, expiry_date, status,
            qty_on_hand, qty_reserved, (qty_on_hand - qty_reserved)::int AS qty_available
     FROM inventory_batches
     WHERE product_id = $1
       AND status = 'AVAILABLE'
       AND (expiry_date IS NULL OR expiry_date >= (NOW() AT TIME ZONE 'Asia/Jakarta')::date)
       AND (qty_on_hand - qty_reserved) > 0
     ORDER BY expiry_date ASC NULLS LAST, id ASC
     FOR UPDATE;
     ```
   - Cancel, dispatch, and the battle-test reset lock batches in the same order (`product_id`, `expiry_date ASC NULLS LAST`, `id`). An earlier version sorted them by `id` only, which could deadlock against a concurrent allocation of the same SKU; `TestCreateAndCancelDoNotDeadlock` covers this.
2. **Capacity Guard (`FOR NO KEY UPDATE` on `locations`):**
   - Putaway and upward opname lock the target location via `SELECT ... FROM locations WHERE id = $1 FOR NO KEY UPDATE` before summing `qty_on_hand` against `max_capacity`.
   - `FOR NO KEY UPDATE` serializes concurrent capacity writers while remaining compatible with PostgreSQL `FOR KEY SHARE` foreign-key checks from concurrent `stock_ledger` inserts.
3. **Cycle Count / Opname (`version` Optimistic Lock):**
   - `PATCH /api/v1/inventory/batches/{id}/opname` requires the client's `version` and executes `UPDATE ... WHERE id = $1 AND version = $2`, incrementing `version = version + 1`.
   - Stale writes return `409 OPTIMISTIC_LOCK_CONFLICT` so the operator refreshes latest stock instead of blindly overwriting concurrent movements.

## Measured Evidence

### 1. PostgreSQL `EXPLAIN (ANALYZE, BUFFERS)` on FEFO Query

On the 18-row seeded dataset, PostgreSQL chooses a 1-page `Seq Scan` (`0.239 ms`). With `SET LOCAL enable_seqscan = off` (representing production table size beyond a single heap page), PostgreSQL uses `idx_inventory_batches_fefo` directly with **zero `Sort` node**:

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

### 2. k6 Concurrency Load Test (`tests/k6/concurrency_test.js`)

Executed against the local Go API + PostgreSQL 17 stack (`40` max VUs, `90` contested iterations across `concurrent_fefo_outbound` and `concurrent_capacity_putaway`):

| Metric | Measured Result |
| :--- | :--- |
| **Total Checks** | `183 / 183` passed (`100.00%`) |
| **Outbound Allocations (`SKU-FNB-001`, qty 5/req)** | `14` created (`201`), `46` rejected (`409 INSUFFICIENT_STOCK`), `0` oversell |
| **Capacity Putaways (`ZN-A-R01-B01`, qty 1/req)** | `8` created (`201`), `22` rejected (`409 LOCATION_CAPACITY_EXCEEDED`), `0` over-capacity |
| **Unexpected Server Errors / Deadlocks (`5xx`)** | `0` (`http_req_failed: 0.00%`) |
| **Latency (`http_req_duration`)** | `avg=920.32ms`, `med=557.14ms`, `p(95)=2.04s`, `max=2.51s` |
| **Throughput** | `30.71 req/s` (`93` HTTP requests in `3.0s`) |

## Consequences

- **Pros:** Zero oversell, zero over-capacity, zero `40P01` deadlocks under burst contention, and safe human-in-the-loop opname conflict detection.
- **Cons:** High-contention single-SKU or single-bin bursts serialize on row locks (reflected in `p(95)=2.04s` when 40 VUs hit the exact same SKU/bin simultaneously).
