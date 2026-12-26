-- name: LockProductIDBySKU :one
-- NO KEY UPDATE serializes resets but lets orders in progress take their foreign key lock
SELECT id
FROM products
WHERE sku = $1
FOR NO KEY UPDATE;

-- name: DeleteSingleProductOutboundOrders :exec
-- orders that also hold other products are kept, deleting them would leak those reservations
DELETE FROM outbound_orders o
WHERE EXISTS (
    SELECT 1 FROM outbound_items i
    WHERE i.outbound_order_id = o.id AND i.product_id = $1
)
AND NOT EXISTS (
    SELECT 1 FROM outbound_items i
    WHERE i.outbound_order_id = o.id AND i.product_id <> $1
);

-- name: LockBattleTestBatches :many
SELECT id
FROM inventory_batches
WHERE product_id = $1
ORDER BY expiry_date ASC NULLS LAST, id ASC
FOR UPDATE;

-- name: PickBattleTestBatch :one
-- a HOLD batch is taken over only when no other sellable batch exists, so one visitor cannot disable the demo
SELECT b.id
FROM inventory_batches b
JOIN locations l ON l.id = b.location_id
WHERE b.product_id = $1
  AND NOT (b.status = 'HOLD' AND EXISTS (
      SELECT 1 FROM inventory_batches s
      WHERE s.location_id = b.location_id AND s.product_id = b.product_id
        AND s.batch_no = b.batch_no AND s.status = 'AVAILABLE'
  ))
ORDER BY
    (b.expiry_date IS NULL OR b.expiry_date >= (NOW() AT TIME ZONE 'Asia/Jakarta')::date) DESC,
    (b.status = 'AVAILABLE') DESC,
    (l.code = 'ZN-C-R01-B01') DESC,
    b.created_at ASC,
    b.id ASC
LIMIT 1;

-- name: ResetBattleTestBatches :exec
-- reservations of the orders that were kept stay in place on top of the target stock
WITH held AS (
    SELECT a.batch_id, SUM(a.qty_allocated)::int AS qty
    FROM outbound_allocations a
    JOIN outbound_items i ON i.id = a.outbound_item_id
    WHERE i.product_id = sqlc.arg('product_id')
      AND a.status IN ('RESERVED', 'PICKED')
    GROUP BY a.batch_id
)
UPDATE inventory_batches b
SET qty_reserved = COALESCE((SELECT qty FROM held WHERE held.batch_id = b.id), 0),
    qty_on_hand = COALESCE((SELECT qty FROM held WHERE held.batch_id = b.id), 0)
        + CASE WHEN b.id = sqlc.arg('battle_batch_id') THEN sqlc.arg('target_qty')::int ELSE 0 END,
    status = CASE WHEN b.id = sqlc.arg('battle_batch_id') THEN 'AVAILABLE' ELSE b.status END,
    version = b.version + 1,
    updated_at = NOW()
WHERE b.product_id = sqlc.arg('product_id');

-- name: GetProductAvailableStock :one
SELECT COALESCE(SUM(qty_on_hand - qty_reserved), 0)::int AS available
FROM inventory_batches
WHERE product_id = $1
  AND status = 'AVAILABLE'
  AND (expiry_date IS NULL OR expiry_date >= (NOW() AT TIME ZONE 'Asia/Jakarta')::date);
