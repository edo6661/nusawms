CREATE TABLE locations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code VARCHAR(32) NOT NULL UNIQUE,
    zone VARCHAR(16) NOT NULL,
    aisle VARCHAR(16) NOT NULL,
    rack VARCHAR(16) NOT NULL,
    bin VARCHAR(16) NOT NULL,
    max_capacity INT NOT NULL CONSTRAINT chk_locations_max_capacity CHECK (max_capacity > 0),
    location_type VARCHAR(16) NOT NULL CONSTRAINT chk_locations_type CHECK (location_type IN ('STORAGE', 'PACKING')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_locations_zone_aisle_rack_bin ON locations (zone, aisle, rack, bin);

CREATE TABLE products (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    sku VARCHAR(64) NOT NULL UNIQUE,
    barcode VARCHAR(64) NOT NULL UNIQUE,
    name VARCHAR(160) NOT NULL,
    base_unit VARCHAR(16) NOT NULL DEFAULT 'PCS',
    min_stock_threshold INT NOT NULL DEFAULT 0 CONSTRAINT chk_products_min_stock CHECK (min_stock_threshold >= 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE inventory_batches (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    location_id UUID NOT NULL REFERENCES locations(id) ON DELETE RESTRICT,
    product_id UUID NOT NULL REFERENCES products(id) ON DELETE RESTRICT,
    batch_no VARCHAR(64) NOT NULL,
    expiry_date DATE NULL,
    status VARCHAR(16) NOT NULL DEFAULT 'AVAILABLE' CONSTRAINT chk_inventory_batches_status CHECK (status IN ('AVAILABLE', 'HOLD')),
    qty_on_hand INT NOT NULL DEFAULT 0,
    qty_reserved INT NOT NULL DEFAULT 0,
    version INT NOT NULL DEFAULT 1 CONSTRAINT chk_inventory_batches_version CHECK (version >= 1),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_inventory_batches_qty_bounds CHECK (qty_on_hand >= 0 AND qty_reserved >= 0 AND qty_reserved <= qty_on_hand),
    CONSTRAINT uq_inventory_batches_loc_prod_batch_status UNIQUE (location_id, product_id, batch_no, status)
);

CREATE INDEX idx_inventory_batches_fefo ON inventory_batches (product_id, status, expiry_date ASC NULLS LAST, id ASC);
CREATE INDEX idx_inventory_batches_location ON inventory_batches (location_id);
CREATE INDEX idx_inventory_batches_expiry ON inventory_batches (expiry_date) WHERE expiry_date IS NOT NULL AND qty_on_hand > 0;

CREATE TABLE stock_ledger (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    location_id UUID NOT NULL REFERENCES locations(id) ON DELETE RESTRICT,
    product_id UUID NOT NULL REFERENCES products(id) ON DELETE RESTRICT,
    batch_id UUID NOT NULL REFERENCES inventory_batches(id) ON DELETE RESTRICT,
    movement_type VARCHAR(24) NOT NULL CONSTRAINT chk_stock_ledger_movement_type CHECK (movement_type IN ('RECEIVE_PUTAWAY', 'RESERVE', 'RELEASE', 'DISPATCH', 'OPNAME_ADJ', 'STATUS_CHANGE')),
    qty_change INT NOT NULL,
    qty_before INT NOT NULL CONSTRAINT chk_stock_ledger_qty_before CHECK (qty_before >= 0),
    qty_after INT NOT NULL CONSTRAINT chk_stock_ledger_qty_after CHECK (qty_after >= 0),
    reference_id VARCHAR(128) NULL,
    notes VARCHAR(255) NULL,
    created_by VARCHAR(64) NOT NULL DEFAULT 'demo-operator',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_stock_ledger_qty_math CHECK (qty_after = qty_before + qty_change)
);

CREATE INDEX idx_stock_ledger_product_created ON stock_ledger (product_id, created_at DESC);
CREATE INDEX idx_stock_ledger_location_created ON stock_ledger (location_id, created_at DESC);
CREATE INDEX idx_stock_ledger_created ON stock_ledger (created_at DESC);

CREATE TABLE outbound_orders (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    order_no VARCHAR(40) NOT NULL UNIQUE,
    status VARCHAR(16) NOT NULL DEFAULT 'PENDING' CONSTRAINT chk_outbound_orders_status CHECK (status IN ('PENDING', 'ALLOCATED', 'PICKED', 'DISPATCHED', 'CANCELLED')),
    tracking_number VARCHAR(64) NULL,
    idempotency_key VARCHAR(128) NULL UNIQUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_outbound_orders_status_created ON outbound_orders (status, created_at DESC);
CREATE INDEX idx_outbound_orders_created ON outbound_orders (created_at DESC);

CREATE TABLE outbound_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    outbound_order_id UUID NOT NULL REFERENCES outbound_orders(id) ON DELETE CASCADE,
    product_id UUID NOT NULL REFERENCES products(id) ON DELETE RESTRICT,
    qty_requested INT NOT NULL CONSTRAINT chk_outbound_items_qty_requested CHECK (qty_requested > 0),
    qty_allocated INT NOT NULL DEFAULT 0 CONSTRAINT chk_outbound_items_qty_allocated CHECK (qty_allocated >= 0),
    qty_picked INT NOT NULL DEFAULT 0 CONSTRAINT chk_outbound_items_qty_picked CHECK (qty_picked >= 0),
    CONSTRAINT chk_outbound_items_qty_bounds CHECK (qty_allocated <= qty_requested AND qty_picked <= qty_allocated),
    CONSTRAINT uq_outbound_items_order_product UNIQUE (outbound_order_id, product_id)
);

CREATE INDEX idx_outbound_items_order ON outbound_items (outbound_order_id);

CREATE TABLE outbound_allocations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    outbound_item_id UUID NOT NULL REFERENCES outbound_items(id) ON DELETE CASCADE,
    batch_id UUID NOT NULL REFERENCES inventory_batches(id) ON DELETE RESTRICT,
    location_id UUID NOT NULL REFERENCES locations(id) ON DELETE RESTRICT,
    qty_allocated INT NOT NULL CONSTRAINT chk_outbound_allocations_qty_allocated CHECK (qty_allocated > 0),
    qty_picked INT NOT NULL DEFAULT 0 CONSTRAINT chk_outbound_allocations_qty_picked CHECK (qty_picked >= 0),
    status VARCHAR(16) NOT NULL DEFAULT 'RESERVED' CONSTRAINT chk_outbound_allocations_status CHECK (status IN ('RESERVED', 'PICKED', 'RELEASED', 'DISPATCHED')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_outbound_allocations_qty_bounds CHECK (qty_picked <= qty_allocated)
);

CREATE INDEX idx_outbound_allocations_item ON outbound_allocations (outbound_item_id);
CREATE INDEX idx_outbound_allocations_batch ON outbound_allocations (batch_id);

CREATE TABLE outbox_events (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    aggregate_type VARCHAR(64) NOT NULL,
    aggregate_id UUID NOT NULL,
    event_type VARCHAR(64) NOT NULL CONSTRAINT chk_outbox_events_type CHECK (event_type IN ('outbound.dispatched', 'chaos.poison_pill')),
    payload JSONB NOT NULL,
    status VARCHAR(16) NOT NULL DEFAULT 'PENDING' CONSTRAINT chk_outbox_events_status CHECK (status IN ('PENDING', 'PUBLISHED', 'FAILED')),
    retry_count INT NOT NULL DEFAULT 0 CONSTRAINT chk_outbox_events_retry_count CHECK (retry_count >= 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    published_at TIMESTAMPTZ NULL
);

CREATE INDEX idx_outbox_events_pending_created ON outbox_events (created_at ASC) WHERE status = 'PENDING';

CREATE TABLE processed_events (
    event_id UUID PRIMARY KEY,
    consumer_name VARCHAR(64) NOT NULL,
    processed_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE dead_letter_events (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    original_event_id UUID NOT NULL,
    routing_key VARCHAR(64) NOT NULL,
    payload JSONB NOT NULL,
    error_reason TEXT NOT NULL,
    status VARCHAR(24) NOT NULL DEFAULT 'PENDING_REPLAY' CONSTRAINT chk_dead_letter_events_status CHECK (status IN ('PENDING_REPLAY', 'REPLAYED', 'DISCARDED')),
    failed_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    replayed_at TIMESTAMPTZ NULL
);

CREATE INDEX idx_dead_letter_events_status_failed ON dead_letter_events (status, failed_at DESC);
CREATE INDEX idx_dead_letter_events_failed ON dead_letter_events (failed_at DESC);
