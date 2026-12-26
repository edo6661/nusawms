export type LocationType = 'STORAGE' | 'PACKING';
export type BatchStatus = 'AVAILABLE' | 'HOLD';
export type MovementType =
  | 'RECEIVE_PUTAWAY'
  | 'RESERVE'
  | 'RELEASE'
  | 'DISPATCH'
  | 'OPNAME_ADJ'
  | 'STATUS_CHANGE';
export type OutboundOrderStatus =
  | 'PENDING'
  | 'ALLOCATED'
  | 'PICKED'
  | 'DISPATCHED'
  | 'CANCELLED';
export type OutboundAllocationStatus = 'RESERVED' | 'PICKED' | 'RELEASED' | 'DISPATCHED';
export type CapacityAlertLevel = 'NORMAL' | 'WARNING' | 'CRITICAL';
export type ExpiryAlertLevel =
  | 'NON_PERISHABLE'
  | 'EXPIRED'
  | 'CRITICAL'
  | 'WARNING'
  | 'OK';

export type ApiErrorCode =
  | 'VALIDATION_ERROR'
  | 'NOT_FOUND'
  | 'LOCATION_CAPACITY_EXCEEDED'
  | 'INSUFFICIENT_STOCK'
  | 'OPTIMISTIC_LOCK_CONFLICT'
  | 'INVALID_STATE_TRANSITION'
  | 'QTY_BELOW_RESERVED'
  | 'COOLDOWN_ACTIVE'
  | 'COURIER_UNAVAILABLE'
  | 'IDEMPOTENCY_KEY_REUSED'
  | 'INTERNAL_ERROR'
  | 'NETWORK_ERROR';

export interface PaginationMeta {
  page: number;
  limit: number;
  total: number;
}

export interface ApiSuccessEnvelope<T> {
  success: true;
  data: T;
  meta?: PaginationMeta;
  trace_id: string;
}

export interface ApiErrorBody {
  code: ApiErrorCode | string;
  message: string;
  details?: Record<string, unknown>;
}

export interface ApiErrorEnvelope {
  success: false;
  error: ApiErrorBody;
  trace_id: string;
}

export interface LocationRackSummary {
  id: string;
  code: string;
  zone: string;
  aisle: string;
  rack: string;
  bin: string;
  max_capacity: number;
  location_type: LocationType;
  current_occupancy: number;
  available_capacity: number;
  occupancy_pct: number;
  capacity_alert: CapacityAlertLevel;
  active_batch_count: number;
  hold_batch_count: number;
  near_expiry_count: number;
  expired_count: number;
}

export interface BatchDetail {
  id: string;
  location_id: string;
  product_id: string;
  sku: string;
  product_name: string;
  batch_no: string;
  expiry_date: string | null;
  status: BatchStatus;
  qty_on_hand: number;
  qty_reserved: number;
  qty_available: number;
  version: number;
  expiry_alert: ExpiryAlertLevel;
  updated_at: string;
}

export interface LocationBatchesResponse {
  location: LocationRackSummary;
  batches: BatchDetail[];
}

export interface InventorySummary {
  total_locations: number;
  total_capacity: number;
  total_occupancy: number;
  utilization_pct: number;
  active_batches: number;
  hold_batches: number;
  total_reserved_units: number;
  near_expiry_batches: number;
  expired_batches: number;
}

export interface StockLedgerEntry {
  id: string;
  location_id: string;
  location_code: string;
  product_id: string;
  sku: string;
  product_name: string;
  batch_id: string;
  batch_no: string;
  movement_type: MovementType;
  qty_change: number;
  qty_before: number;
  qty_after: number;
  reference_id: string | null;
  notes: string | null;
  created_by: string;
  created_at: string;
}

export interface UpdateBatchStatusRequest {
  status: BatchStatus;
  notes?: string;
}

export interface UpdateBatchStatusResponse {
  batch: BatchDetail;
}

export interface ProductSummary {
  id: string;
  sku: string;
  barcode: string;
  name: string;
  base_unit: string;
  min_stock_threshold: number;
  total_on_hand: number;
  total_reserved: number;
  total_available: number;
}

export interface ReceivePutawayRequest {
  location_id: string;
  product_id: string;
  batch_no: string;
  expiry_date?: string | null;
  qty: number;
  reference_id?: string;
  notes?: string;
}

export interface ReceivePutawayResponse {
  batch: BatchDetail;
  location_occupancy: number;
  max_capacity: number;
}

export interface OpnameRequest {
  qty_on_hand: number;
  version: number;
  notes?: string;
}

export interface OpnameResponse {
  batch: BatchDetail;
  qty_change: number;
}

export interface OutboundOrderSummary {
  id: string;
  order_no: string;
  status: OutboundOrderStatus;
  tracking_number: string | null;
  item_count: number;
  total_requested: number;
  total_allocated: number;
  total_picked: number;
  created_at: string;
  updated_at: string;
}

export interface OutboundAllocationDetail {
  id: string;
  batch_id: string;
  batch_no: string;
  expiry_date: string | null;
  location_id: string;
  location_code: string;
  zone: string;
  aisle: string;
  rack: string;
  bin: string;
  qty_allocated: number;
  qty_picked: number;
  status: OutboundAllocationStatus;
}

export interface OutboundOrderItemDetail {
  id: string;
  product_id: string;
  sku: string;
  product_name: string;
  qty_requested: number;
  qty_allocated: number;
  qty_picked: number;
  allocations: OutboundAllocationDetail[];
}

export interface OutboundOrderDetail extends OutboundOrderSummary {
  idempotency_key: string | null;
  items: OutboundOrderItemDetail[];
}

export interface CreateOutboundOrderRequest {
  items: Array<{
    product_id: string;
    qty_requested: number;
  }>;
}

export type CourierChaosMode = 'HEALTHY' | 'ERROR' | 'DELAY_5S';
export type CircuitBreakerState = 'CLOSED' | 'OPEN' | 'HALF_OPEN';
export type DeadLetterEventStatus = 'PENDING_REPLAY' | 'REPLAYED' | 'DISCARDED';

export interface BattleTestResult {
  sku: string;
  initial_stock: number;
  total_requests: number;
  succeeded: number;
  rejected_conflict: number;
  final_available: number;
  oversell: number;
  deadlocks: number;
  unexpected_errors: number;
  duration_ms: number;
  cooldown_seconds: number;
}

export interface CircuitBreakerCounts {
  requests: number;
  total_successes: number;
  total_failures: number;
  consecutive_successes: number;
  consecutive_failures: number;
}

export interface CircuitBreakerStatus {
  state: CircuitBreakerState;
  mode: CourierChaosMode;
  auto_revert_in_seconds: number;
  counts: CircuitBreakerCounts;
}

export interface SetCircuitBreakerModeRequest {
  mode: CourierChaosMode;
}

export interface CircuitBreakerProbeResult {
  tracking_number: string;
  latency_ms: number;
  breaker: CircuitBreakerStatus;
}

export interface PoisonPillResponse {
  event_id: string;
  event_type: 'chaos.poison_pill' | string;
  status: string;
}

export interface DeadLetterEvent {
  id: string;
  original_event_id: string;
  routing_key: string;
  payload: unknown;
  error_reason: string;
  status: DeadLetterEventStatus;
  failed_at: string;
  replayed_at: string | null;
}

export interface ReplayDlqResponse {
  dlq_event: DeadLetterEvent;
  replay_outbox_id: string;
}
