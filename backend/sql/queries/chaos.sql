-- name: GetProductIDBySKUForUpdate :one
SELECT id
FROM products
WHERE sku = $1
FOR UPDATE;

-- name: DeleteOutboundOrdersByProductID :exec
DELETE FROM outbound_orders
WHERE id IN (
    SELECT outbound_order_id
    FROM outbound_items
    WHERE product_id = $1
);

-- name: ResetBattleTestBatchesByProductID :execrows
UPDATE inventory_batches b
SET qty_on_hand = CASE WHEN l.code = 'ZN-C-R01-B01' THEN sqlc.arg('target_qty')::int ELSE 0 END,
    qty_reserved = 0,
    status = 'AVAILABLE',
    version = b.version + 1,
    updated_at = NOW()
FROM locations l
WHERE b.location_id = l.id
  AND b.product_id = sqlc.arg('product_id');

-- name: GetProductAvailableStock :one
SELECT COALESCE(SUM(qty_on_hand - qty_reserved), 0)::int AS available
FROM inventory_batches
WHERE product_id = $1
  AND status = 'AVAILABLE'
  AND (expiry_date IS NULL OR expiry_date >= (NOW() AT TIME ZONE 'Asia/Jakarta')::date);
