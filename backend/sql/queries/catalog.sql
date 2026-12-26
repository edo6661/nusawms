-- name: ListLocationRackSummaries :many
SELECT
    l.id,
    l.code,
    l.zone,
    l.aisle,
    l.rack,
    l.bin,
    l.max_capacity,
    l.location_type,
    COALESCE(SUM(b.qty_on_hand), 0)::int AS current_occupancy,
    COUNT(b.id) FILTER (WHERE b.qty_on_hand > 0 AND b.status = 'AVAILABLE')::int AS active_batch_count,
    COUNT(b.id) FILTER (WHERE b.qty_on_hand > 0 AND b.status = 'HOLD')::int AS hold_batch_count,
    COUNT(b.id) FILTER (
        WHERE b.qty_on_hand > 0
          AND b.expiry_date IS NOT NULL
          AND b.expiry_date >= (NOW() AT TIME ZONE 'Asia/Jakarta')::date
          AND b.expiry_date <= ((NOW() AT TIME ZONE 'Asia/Jakarta')::date + INTERVAL '30 days')::date
    )::int AS near_expiry_count,
    COUNT(b.id) FILTER (
        WHERE b.qty_on_hand > 0
          AND b.expiry_date IS NOT NULL
          AND b.expiry_date < (NOW() AT TIME ZONE 'Asia/Jakarta')::date
    )::int AS expired_count
FROM locations l
LEFT JOIN inventory_batches b ON b.location_id = l.id
WHERE (sqlc.narg('zone')::text IS NULL OR l.zone = sqlc.narg('zone'))
  AND (sqlc.narg('location_type')::text IS NULL OR l.location_type = sqlc.narg('location_type'))
GROUP BY l.id
ORDER BY l.zone ASC, l.aisle ASC, l.rack ASC, l.bin ASC;

-- name: GetLocationRackSummaryByID :one
SELECT
    l.id,
    l.code,
    l.zone,
    l.aisle,
    l.rack,
    l.bin,
    l.max_capacity,
    l.location_type,
    COALESCE(SUM(b.qty_on_hand), 0)::int AS current_occupancy,
    COUNT(b.id) FILTER (WHERE b.qty_on_hand > 0 AND b.status = 'AVAILABLE')::int AS active_batch_count,
    COUNT(b.id) FILTER (WHERE b.qty_on_hand > 0 AND b.status = 'HOLD')::int AS hold_batch_count,
    COUNT(b.id) FILTER (
        WHERE b.qty_on_hand > 0
          AND b.expiry_date IS NOT NULL
          AND b.expiry_date >= (NOW() AT TIME ZONE 'Asia/Jakarta')::date
          AND b.expiry_date <= ((NOW() AT TIME ZONE 'Asia/Jakarta')::date + INTERVAL '30 days')::date
    )::int AS near_expiry_count,
    COUNT(b.id) FILTER (
        WHERE b.qty_on_hand > 0
          AND b.expiry_date IS NOT NULL
          AND b.expiry_date < (NOW() AT TIME ZONE 'Asia/Jakarta')::date
    )::int AS expired_count
FROM locations l
LEFT JOIN inventory_batches b ON b.location_id = l.id
WHERE l.id = $1
GROUP BY l.id;

-- name: ListBatchesByLocationID :many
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
WHERE b.location_id = $1
  AND b.qty_on_hand > 0
ORDER BY b.expiry_date ASC NULLS LAST, b.batch_no ASC, b.id ASC;

-- name: CountProducts :one
SELECT COUNT(*)::bigint
FROM products p
WHERE (
    sqlc.narg('search')::text IS NULL
    OR p.sku ILIKE '%' || sqlc.narg('search') || '%'
    OR p.barcode ILIKE '%' || sqlc.narg('search') || '%'
    OR p.name ILIKE '%' || sqlc.narg('search') || '%'
);

-- name: ListProducts :many
SELECT
    p.id,
    p.sku,
    p.barcode,
    p.name,
    p.base_unit,
    p.min_stock_threshold,
    COALESCE(SUM(b.qty_on_hand), 0)::int AS total_on_hand,
    COALESCE(SUM(b.qty_reserved), 0)::int AS total_reserved,
    COALESCE(SUM(b.qty_on_hand - b.qty_reserved) FILTER (
        WHERE b.status = 'AVAILABLE'
          AND (b.expiry_date IS NULL OR b.expiry_date >= (NOW() AT TIME ZONE 'Asia/Jakarta')::date)
    ), 0)::int AS total_available
FROM products p
LEFT JOIN inventory_batches b ON b.product_id = p.id
WHERE (
    sqlc.narg('search')::text IS NULL
    OR p.sku ILIKE '%' || sqlc.narg('search') || '%'
    OR p.barcode ILIKE '%' || sqlc.narg('search') || '%'
    OR p.name ILIKE '%' || sqlc.narg('search') || '%'
)
GROUP BY p.id
ORDER BY p.sku ASC
LIMIT $1 OFFSET $2;

-- name: GetInventorySummary :one
SELECT
    (SELECT COUNT(*)::int FROM locations) AS total_locations,
    (SELECT COALESCE(SUM(max_capacity), 0)::int FROM locations) AS total_capacity,
    COALESCE(SUM(b.qty_on_hand), 0)::int AS total_occupancy,
    COUNT(b.id) FILTER (WHERE b.qty_on_hand > 0 AND b.status = 'AVAILABLE')::int AS active_batches,
    COUNT(b.id) FILTER (WHERE b.qty_on_hand > 0 AND b.status = 'HOLD')::int AS hold_batches,
    COALESCE(SUM(b.qty_reserved), 0)::int AS total_reserved_units,
    COUNT(b.id) FILTER (
        WHERE b.qty_on_hand > 0
          AND b.expiry_date IS NOT NULL
          AND b.expiry_date >= (NOW() AT TIME ZONE 'Asia/Jakarta')::date
          AND b.expiry_date <= ((NOW() AT TIME ZONE 'Asia/Jakarta')::date + INTERVAL '30 days')::date
    )::int AS near_expiry_batches,
    COUNT(b.id) FILTER (
        WHERE b.qty_on_hand > 0
          AND b.expiry_date IS NOT NULL
          AND b.expiry_date < (NOW() AT TIME ZONE 'Asia/Jakarta')::date
    )::int AS expired_batches
FROM inventory_batches b;

-- name: CountStockLedger :one
SELECT COUNT(*)::bigint
FROM stock_ledger sl
WHERE (sqlc.narg('product_id')::uuid IS NULL OR sl.product_id = sqlc.narg('product_id'))
  AND (sqlc.narg('location_id')::uuid IS NULL OR sl.location_id = sqlc.narg('location_id'))
  AND (sqlc.narg('movement_type')::text IS NULL OR sl.movement_type = sqlc.narg('movement_type'));

-- name: ListStockLedger :many
SELECT
    sl.id,
    sl.location_id,
    l.code AS location_code,
    sl.product_id,
    p.sku,
    p.name AS product_name,
    sl.batch_id,
    b.batch_no,
    sl.movement_type,
    sl.qty_change,
    sl.qty_before,
    sl.qty_after,
    sl.reference_id,
    sl.notes,
    sl.created_by,
    sl.created_at
FROM stock_ledger sl
JOIN locations l ON l.id = sl.location_id
JOIN products p ON p.id = sl.product_id
JOIN inventory_batches b ON b.id = sl.batch_id
WHERE (sqlc.narg('product_id')::uuid IS NULL OR sl.product_id = sqlc.narg('product_id'))
  AND (sqlc.narg('location_id')::uuid IS NULL OR sl.location_id = sqlc.narg('location_id'))
  AND (sqlc.narg('movement_type')::text IS NULL OR sl.movement_type = sqlc.narg('movement_type'))
ORDER BY sl.created_at DESC, sl.id DESC
LIMIT $1 OFFSET $2;
