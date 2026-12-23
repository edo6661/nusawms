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
