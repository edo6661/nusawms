import { apiRequest, type ApiResult } from '../../../lib/api-client';
import type {
  CreateOutboundOrderRequest,
  MovementType,
  OpnameRequest,
  OpnameResponse,
  OutboundOrderDetail,
  OutboundOrderStatus,
  OutboundOrderSummary,
  ProductSummary,
  ReceivePutawayRequest,
  ReceivePutawayResponse,
  StockLedgerEntry,
} from '../../../types/api';

export async function fetchProducts(params?: {
  search?: string;
  page?: number;
  limit?: number;
}): Promise<ApiResult<ProductSummary[]>> {
  const qs = new URLSearchParams();
  if (params?.search) qs.set('search', params.search);
  qs.set('page', String(params?.page ?? 1));
  qs.set('limit', String(params?.limit ?? 100));
  return apiRequest<ProductSummary[]>(`/products?${qs.toString()}`);
}

export async function receivePutaway(
  payload: ReceivePutawayRequest,
): Promise<ReceivePutawayResponse> {
  const res = await apiRequest<ReceivePutawayResponse>('/inventory/receive-putaway', {
    method: 'POST',
    body: JSON.stringify(payload),
  });
  return res.data;
}

export async function submitOpname(batchId: string, payload: OpnameRequest): Promise<OpnameResponse> {
  const res = await apiRequest<OpnameResponse>(
    `/inventory/batches/${encodeURIComponent(batchId)}/opname`,
    {
      method: 'PATCH',
      body: JSON.stringify(payload),
    },
  );
  return res.data;
}

export async function fetchOutboundOrders(params?: {
  status?: OutboundOrderStatus | '';
  page?: number;
  limit?: number;
}): Promise<ApiResult<OutboundOrderSummary[]>> {
  const qs = new URLSearchParams();
  if (params?.status) qs.set('status', params.status);
  qs.set('page', String(params?.page ?? 1));
  qs.set('limit', String(params?.limit ?? 20));
  return apiRequest<OutboundOrderSummary[]>(`/outbound/orders?${qs.toString()}`);
}

export async function fetchOutboundOrderDetail(orderId: string): Promise<OutboundOrderDetail> {
  const res = await apiRequest<OutboundOrderDetail>(
    `/outbound/orders/${encodeURIComponent(orderId)}`,
  );
  return res.data;
}

export async function createOutboundOrder(
  payload: CreateOutboundOrderRequest,
  idempotencyKey: string,
): Promise<OutboundOrderDetail> {
  const res = await apiRequest<OutboundOrderDetail>('/outbound/orders', {
    method: 'POST',
    headers: {
      'Idempotency-Key': idempotencyKey,
    },
    body: JSON.stringify(payload),
  });
  return res.data;
}

export async function pickOutboundOrder(orderId: string): Promise<OutboundOrderDetail> {
  const res = await apiRequest<OutboundOrderDetail>(
    `/outbound/orders/${encodeURIComponent(orderId)}/pick`,
    { method: 'POST' },
  );
  return res.data;
}

export async function dispatchOutboundOrder(orderId: string): Promise<OutboundOrderDetail> {
  const res = await apiRequest<OutboundOrderDetail>(
    `/outbound/orders/${encodeURIComponent(orderId)}/dispatch`,
    { method: 'POST' },
  );
  return res.data;
}

export async function cancelOutboundOrder(orderId: string): Promise<OutboundOrderDetail> {
  const res = await apiRequest<OutboundOrderDetail>(
    `/outbound/orders/${encodeURIComponent(orderId)}/cancel`,
    { method: 'POST' },
  );
  return res.data;
}

export async function fetchLedger(params?: {
  productId?: string;
  locationId?: string;
  movementType?: MovementType | '';
  page?: number;
  limit?: number;
}): Promise<ApiResult<StockLedgerEntry[]>> {
  const qs = new URLSearchParams();
  if (params?.productId) qs.set('product_id', params.productId);
  if (params?.locationId) qs.set('location_id', params.locationId);
  if (params?.movementType) qs.set('movement_type', params.movementType);
  qs.set('page', String(params?.page ?? 1));
  qs.set('limit', String(params?.limit ?? 20));
  return apiRequest<StockLedgerEntry[]>(`/ledger?${qs.toString()}`);
}
