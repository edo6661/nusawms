-- name: GetOutboundOrderIDByIdempotencyKey :one
SELECT id
FROM outbound_orders
WHERE idempotency_key = $1
LIMIT 1;

-- name: InsertOutboundOrder :one
INSERT INTO outbound_orders (order_no, status, idempotency_key)
VALUES ($1, $2, $3)
RETURNING id, order_no, status, tracking_number, idempotency_key, created_at, updated_at;

-- name: LockOutboundOrderForUpdate :one
SELECT id, order_no, status, tracking_number, idempotency_key, created_at, updated_at
FROM outbound_orders
WHERE id = $1
FOR UPDATE;

-- name: UpdateOutboundOrderStatus :exec
UPDATE outbound_orders
SET status = $2,
    tracking_number = COALESCE($3, tracking_number),
    updated_at = NOW()
WHERE id = $1;

-- name: CountOutboundOrders :one
SELECT COUNT(*) AS total
FROM outbound_orders
WHERE (sqlc.narg('status')::varchar IS NULL OR status = sqlc.narg('status'));

-- name: ListOutboundOrders :many
SELECT
  o.id,
  o.order_no,
  o.status,
  o.tracking_number,
  COUNT(i.id)::int AS item_count,
  COALESCE(SUM(i.qty_requested), 0)::int AS total_requested,
  COALESCE(SUM(i.qty_allocated), 0)::int AS total_allocated,
  COALESCE(SUM(i.qty_picked), 0)::int AS total_picked,
  o.created_at,
  o.updated_at
FROM outbound_orders o
LEFT JOIN outbound_items i ON i.outbound_order_id = o.id
WHERE (sqlc.narg('status')::varchar IS NULL OR o.status = sqlc.narg('status'))
GROUP BY o.id
ORDER BY o.created_at DESC
LIMIT $1 OFFSET $2;

-- name: GetOutboundOrderHeader :one
SELECT
  o.id,
  o.order_no,
  o.status,
  o.tracking_number,
  o.idempotency_key,
  COUNT(i.id)::int AS item_count,
  COALESCE(SUM(i.qty_requested), 0)::int AS total_requested,
  COALESCE(SUM(i.qty_allocated), 0)::int AS total_allocated,
  COALESCE(SUM(i.qty_picked), 0)::int AS total_picked,
  o.created_at,
  o.updated_at
FROM outbound_orders o
LEFT JOIN outbound_items i ON i.outbound_order_id = o.id
WHERE o.id = $1
GROUP BY o.id;

-- name: ListOutboundOrderItems :many
SELECT
  i.id,
  i.product_id,
  p.sku,
  p.name AS product_name,
  i.qty_requested,
  i.qty_allocated,
  i.qty_picked
FROM outbound_items i
JOIN products p ON p.id = i.product_id
WHERE i.outbound_order_id = $1
ORDER BY p.sku ASC;

-- name: ListOutboundOrderAllocations :many
SELECT
  a.id,
  a.outbound_item_id,
  a.batch_id,
  b.batch_no,
  b.expiry_date,
  a.location_id,
  l.code AS location_code,
  l.zone,
  l.aisle,
  l.rack,
  l.bin,
  a.qty_allocated,
  a.qty_picked,
  a.status
FROM outbound_allocations a
JOIN outbound_items i ON i.id = a.outbound_item_id
JOIN inventory_batches b ON b.id = a.batch_id
JOIN locations l ON l.id = a.location_id
WHERE i.outbound_order_id = $1
ORDER BY l.zone ASC, l.aisle ASC, l.rack ASC, l.bin ASC, a.id ASC;

-- name: LockFEFOEligibleBatches :many
SELECT
  id,
  location_id,
  product_id,
  batch_no,
  expiry_date,
  qty_on_hand,
  qty_reserved,
  (qty_on_hand - qty_reserved)::int AS qty_available
FROM inventory_batches
WHERE product_id = $1
  AND status = 'AVAILABLE'
  AND (expiry_date IS NULL OR expiry_date >= (NOW() AT TIME ZONE 'Asia/Jakarta')::date)
  AND (qty_on_hand - qty_reserved) > 0
ORDER BY expiry_date ASC NULLS LAST, id ASC
FOR UPDATE;

-- name: InsertOutboundItem :one
INSERT INTO outbound_items (outbound_order_id, product_id, qty_requested, qty_allocated, qty_picked)
VALUES ($1, $2, $3, $4, 0)
RETURNING id;

-- name: InsertOutboundAllocation :exec
INSERT INTO outbound_allocations (outbound_item_id, batch_id, location_id, qty_allocated, qty_picked, status)
VALUES ($1, $2, $3, $4, 0, $5);

-- name: ReserveBatchStock :one
UPDATE inventory_batches
SET qty_reserved = qty_reserved + $2,
    updated_at = NOW()
WHERE id = $1
RETURNING (qty_on_hand - (qty_reserved - $2))::int AS qty_available_before;

-- name: MarkOutboundItemsPicked :exec
UPDATE outbound_items
SET qty_picked = qty_allocated
WHERE outbound_order_id = $1;

-- name: MarkOutboundAllocationsPicked :exec
UPDATE outbound_allocations a
SET qty_picked = a.qty_allocated,
    status = 'PICKED',
    updated_at = NOW()
FROM outbound_items i
WHERE a.outbound_item_id = i.id
  AND i.outbound_order_id = $1;

-- name: ListOrderAllocationsForBatchLock :many
SELECT
  a.id AS allocation_id,
  a.batch_id,
  a.location_id,
  i.product_id,
  a.qty_allocated
FROM outbound_allocations a
JOIN outbound_items i ON i.id = a.outbound_item_id
WHERE i.outbound_order_id = $1
  AND a.status IN ('RESERVED', 'PICKED')
ORDER BY a.batch_id ASC, a.id ASC;

-- name: LockInventoryBatchesByIDs :many
-- same order as order creation (product, then FEFO), so cancel and dispatch cannot deadlock with it
SELECT id, qty_on_hand, qty_reserved
FROM inventory_batches
WHERE id = ANY($1::uuid[])
ORDER BY product_id ASC, expiry_date ASC NULLS LAST, id ASC
FOR UPDATE;

-- name: DispatchBatchStock :one
UPDATE inventory_batches
SET qty_on_hand = qty_on_hand - $2,
    qty_reserved = qty_reserved - $2,
    version = version + 1,
    updated_at = NOW()
WHERE id = $1
RETURNING (qty_on_hand + $2)::int AS qty_on_hand_before;

-- name: ReleaseBatchStock :one
UPDATE inventory_batches
SET qty_reserved = qty_reserved - $2,
    updated_at = NOW()
WHERE id = $1
RETURNING (qty_on_hand - (qty_reserved + $2))::int AS qty_available_before;

-- name: UpdateOrderAllocationsStatus :exec
UPDATE outbound_allocations a
SET status = $2,
    updated_at = NOW()
FROM outbound_items i
WHERE a.outbound_item_id = i.id
  AND i.outbound_order_id = $1
  AND a.status IN ('RESERVED', 'PICKED');

-- name: InsertOutboxEvent :one
INSERT INTO outbox_events (aggregate_type, aggregate_id, event_type, payload, status)
VALUES ($1, $2, $3, $4, 'PENDING')
RETURNING id;
