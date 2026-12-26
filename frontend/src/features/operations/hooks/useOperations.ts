import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import type {
  CreateOutboundOrderRequest,
  MovementType,
  OpnameRequest,
  OutboundOrderStatus,
  ReceivePutawayRequest,
} from '../../../types/api';
import { rackMapKeys } from '../../rack-map/hooks/useRackMap';
import {
  cancelOutboundOrder,
  createOutboundOrder,
  dispatchOutboundOrder,
  fetchLedger,
  fetchOutboundOrderDetail,
  fetchOutboundOrders,
  fetchProducts,
  pickOutboundOrder,
  receivePutaway,
  submitOpname,
} from '../api/operationsApi';

export const operationsKeys = {
  products: ['products'] as const,
  outboundOrders: (status: string, page: number, limit: number) =>
    ['outbound-orders', status || 'ALL', page, limit] as const,
  outboundOrderDetail: (orderId: string) => ['outbound-order', orderId] as const,
  ledger: (productId: string, locationId: string, movementType: string, page: number, limit: number) =>
    ['ledger', productId || 'ALL', locationId || 'ALL', movementType || 'ALL', page, limit] as const,
};

export function useProducts() {
  return useQuery({
    queryKey: operationsKeys.products,
    queryFn: async () => {
      const res = await fetchProducts({ page: 1, limit: 100 });
      return res.data;
    },
  });
}

export function useOutboundOrders(params: {
  status?: OutboundOrderStatus | '';
  page: number;
  limit?: number;
}) {
  const limit = params.limit ?? 20;
  const status = params.status ?? '';
  return useQuery({
    queryKey: operationsKeys.outboundOrders(status, params.page, limit),
    queryFn: () => fetchOutboundOrders({ status, page: params.page, limit }),
  });
}

export function useOutboundOrderDetail(orderId: string | null) {
  return useQuery({
    queryKey: operationsKeys.outboundOrderDetail(orderId ?? ''),
    queryFn: () => fetchOutboundOrderDetail(orderId!),
    enabled: Boolean(orderId),
  });
}

export function useLedgerList(params: {
  productId?: string;
  locationId?: string;
  movementType?: MovementType | '';
  page: number;
  limit?: number;
}) {
  const limit = params.limit ?? 20;
  return useQuery({
    queryKey: operationsKeys.ledger(
      params.productId ?? '',
      params.locationId ?? '',
      params.movementType ?? '',
      params.page,
      limit,
    ),
    queryFn: () =>
      fetchLedger({
        productId: params.productId,
        locationId: params.locationId,
        movementType: params.movementType,
        page: params.page,
        limit,
      }),
  });
}

async function invalidateInventoryQueries(qc: ReturnType<typeof useQueryClient>, locationId?: string | null) {
  await Promise.all([
    qc.invalidateQueries({ queryKey: ['locations'] }),
    qc.invalidateQueries({ queryKey: rackMapKeys.summary }),
    qc.invalidateQueries({ queryKey: operationsKeys.products }),
    qc.invalidateQueries({ queryKey: ['ledger'] }),
    ...(locationId
      ? [
          qc.invalidateQueries({ queryKey: rackMapKeys.batches(locationId) }),
          qc.invalidateQueries({ queryKey: rackMapKeys.ledger(locationId) }),
        ]
      : [
          qc.invalidateQueries({ queryKey: ['location-batches'] }),
          qc.invalidateQueries({ queryKey: ['location-ledger'] }),
        ]),
  ]);
}

export function useReceivePutaway() {
  const qc = useQueryClient();

  return useMutation({
    mutationFn: (payload: ReceivePutawayRequest) => receivePutaway(payload),
    onSuccess: async (_data, variables) => {
      const targetLocationId = variables.location_id;
      await invalidateInventoryQueries(qc, targetLocationId);
    },
  });
}

export function useOpnameMutation(locationId: string | null) {
  const qc = useQueryClient();

  return useMutation({
    mutationFn: ({ batchId, payload }: { batchId: string; payload: OpnameRequest }) =>
      submitOpname(batchId, payload),
    onSuccess: async () => {
      const targetLocationId = locationId;
      await invalidateInventoryQueries(qc, targetLocationId);
    },
  });
}

export function useCreateOutboundOrder() {
  const qc = useQueryClient();

  return useMutation({
    mutationFn: ({
      payload,
      idempotencyKey,
    }: {
      payload: CreateOutboundOrderRequest;
      idempotencyKey: string;
    }) => createOutboundOrder(payload, idempotencyKey),
    onSuccess: async () => {
      await Promise.all([
        qc.invalidateQueries({ queryKey: ['outbound-orders'] }),
        invalidateInventoryQueries(qc),
      ]);
    },
  });
}

// order actions refresh on failure too, a conflict means the order on screen is out of date
export function usePickOutboundOrder() {
  const qc = useQueryClient();

  return useMutation({
    mutationFn: (orderId: string) => pickOutboundOrder(orderId),
    onSettled: async (_data, _error, orderId) => {
      const targetOrderId = orderId;
      await Promise.all([
        qc.invalidateQueries({ queryKey: ['outbound-orders'] }),
        qc.invalidateQueries({ queryKey: operationsKeys.outboundOrderDetail(targetOrderId) }),
      ]);
    },
  });
}

export function useDispatchOutboundOrder() {
  const qc = useQueryClient();

  return useMutation({
    mutationFn: (orderId: string) => dispatchOutboundOrder(orderId),
    onSettled: async (_data, _error, orderId) => {
      const targetOrderId = orderId;
      await Promise.all([
        qc.invalidateQueries({ queryKey: ['outbound-orders'] }),
        qc.invalidateQueries({ queryKey: operationsKeys.outboundOrderDetail(targetOrderId) }),
        invalidateInventoryQueries(qc),
      ]);
    },
  });
}

export function useCancelOutboundOrder() {
  const qc = useQueryClient();

  return useMutation({
    mutationFn: (orderId: string) => cancelOutboundOrder(orderId),
    onSettled: async (_data, _error, orderId) => {
      const targetOrderId = orderId;
      await Promise.all([
        qc.invalidateQueries({ queryKey: ['outbound-orders'] }),
        qc.invalidateQueries({ queryKey: operationsKeys.outboundOrderDetail(targetOrderId) }),
        invalidateInventoryQueries(qc),
      ]);
    },
  });
}
