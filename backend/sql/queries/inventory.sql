-- name: LockLocationByID :one
-- FOR NO KEY UPDATE serializes capacity writers without conflicting with FK FOR KEY SHARE locks from stock_ledger inserts
SELECT id, code, max_capacity
FROM locations
WHERE id = $1
FOR NO KEY UPDATE;

-- name: GetProductBasicByID :one
SELECT id, sku, name
FROM products
WHERE id = $1;

-- name: GetLocationOccupancy :one
SELECT COALESCE(SUM(qty_on_hand), 0)::int AS current_occupancy
FROM inventory_batches
WHERE location_id = $1;

-- name: GetBatchByNaturalKeyForUpdate :one
SELECT
    id,
    location_id,
    product_id,
    batch_no,
    expiry_date,
    status,
    qty_on_hand,
    qty_reserved,
    (qty_on_hand - qty_reserved)::int AS qty_available,
    version,
    updated_at
FROM inventory_batches
WHERE location_id = $1
  AND product_id = $2
  AND batch_no = $3
  AND status = $4
FOR UPDATE;

-- name: InsertInventoryBatch :one
INSERT INTO inventory_batches (
    location_id,
    product_id,
    batch_no,
    expiry_date,
    status,
    qty_on_hand,
    qty_reserved,
    version
)
VALUES ($1, $2, $3, $4, $5, $6, 0, 1)
RETURNING
    id,
    location_id,
    product_id,
    batch_no,
    expiry_date,
    status,
    qty_on_hand,
    qty_reserved,
    (qty_on_hand - qty_reserved)::int AS qty_available,
    version,
    updated_at;

-- name: IncrementBatchQtyOnHand :one
UPDATE inventory_batches
SET qty_on_hand = qty_on_hand + $2,
    version = version + 1,
    updated_at = NOW()
WHERE id = $1
RETURNING
    id,
    location_id,
    product_id,
    batch_no,
    expiry_date,
    status,
    qty_on_hand,
    qty_reserved,
    (qty_on_hand - qty_reserved)::int AS qty_available,
    version,
    updated_at;

-- name: GetBatchDetailByID :one
SELECT
    b.id,
    b.location_id,
    b.product_id,
    p.sku,
    p.name AS product_name,
    b.batch_no,
    b.expiry_date,
    b.status,
    b.qty_on_hand,
    b.qty_reserved,
    (b.qty_on_hand - b.qty_reserved)::int AS qty_available,
    b.version,
    b.updated_at
FROM inventory_batches b
JOIN products p ON p.id = b.product_id
WHERE b.id = $1;

-- name: GetBatchDetailByIDForUpdate :one
SELECT
    b.id,
    b.location_id,
    b.product_id,
    p.sku,
    p.name AS product_name,
    b.batch_no,
    b.expiry_date,
    b.status,
    b.qty_on_hand,
    b.qty_reserved,
    (b.qty_on_hand - b.qty_reserved)::int AS qty_available,
    b.version,
    b.updated_at
FROM inventory_batches b
JOIN products p ON p.id = b.product_id
WHERE b.id = $1
FOR UPDATE OF b;

-- name: UpdateBatchQtyOptimistic :one
UPDATE inventory_batches
SET qty_on_hand = $2,
    version = version + 1,
    updated_at = NOW()
WHERE id = $1
  AND version = $3
  AND qty_reserved <= $2
RETURNING
    id,
    location_id,
    product_id,
    batch_no,
    expiry_date,
    status,
    qty_on_hand,
    qty_reserved,
    (qty_on_hand - qty_reserved)::int AS qty_available,
    version,
    updated_at;

-- name: ExistsSiblingBatch :one
SELECT EXISTS (
    SELECT 1
    FROM inventory_batches
    WHERE location_id = $1
      AND product_id = $2
      AND batch_no = $3
      AND status = $4
      AND id <> $5
) AS exists;

-- name: UpdateBatchStatus :one
UPDATE inventory_batches
SET status = $2,
    version = version + 1,
    updated_at = NOW()
WHERE id = $1
RETURNING
    id,
    location_id,
    product_id,
    batch_no,
    expiry_date,
    status,
    qty_on_hand,
    qty_reserved,
    (qty_on_hand - qty_reserved)::int AS qty_available,
    version,
    updated_at;

-- name: InsertStockLedger :exec
INSERT INTO stock_ledger (
    location_id,
    product_id,
    batch_id,
    movement_type,
    qty_change,
    qty_before,
    qty_after,
    reference_id,
    notes,
    created_by
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10);
