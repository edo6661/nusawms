import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import {
  fetchInventorySummary,
  fetchLocationBatches,
  fetchLocationLedger,
  fetchLocations,
  updateBatchStatus,
} from '../api/rackMapApi';
import { fetchOutboundOrders } from '../../operations/api/operationsApi';
import type { BatchStatus } from '../../../types/api';

export const rackMapKeys = {
  locations: (zone?: string) => ['locations', zone ?? 'ALL'] as const,
  summary: ['inventory-summary'] as const,
  batches: (locationId: string) => ['location-batches', locationId] as const,
  ledger: (locationId: string) => ['location-ledger', locationId] as const,
  reservedOrders: ['outbound-orders', 'RESERVED_ACTIVE'] as const,
};

export function useLocations(zone?: string, enabled = true) {
  return useQuery({
    queryKey: rackMapKeys.locations(zone),
    queryFn: () => fetchLocations(zone),
    enabled,
    refetchInterval: enabled ? 2000 : false,
  });
}

export function useReservedOutboundOrders(enabled: boolean) {
  return useQuery({
    queryKey: rackMapKeys.reservedOrders,
    queryFn: async () => {
      const [allocated, picked] = await Promise.all([
        fetchOutboundOrders({ status: 'ALLOCATED', page: 1, limit: 100 }),
        fetchOutboundOrders({ status: 'PICKED', page: 1, limit: 100 }),
      ]);
      return [...allocated.data, ...picked.data].sort(
        (a, b) =>
          b.total_allocated - a.total_allocated || b.created_at.localeCompare(a.created_at),
      );
    },
    enabled,
    refetchInterval: enabled ? 2000 : false,
  });
}

export function useInventorySummary() {
  return useQuery({
    queryKey: rackMapKeys.summary,
    queryFn: fetchInventorySummary,
    refetchInterval: 2000,
  });
}

export function useLocationBatches(locationId: string | null) {
  return useQuery({
    queryKey: rackMapKeys.batches(locationId ?? ''),
    queryFn: () => fetchLocationBatches(locationId!),
    enabled: Boolean(locationId),
    refetchInterval: 2000,
  });
}

export function useLocationLedger(locationId: string | null) {
  return useQuery({
    queryKey: rackMapKeys.ledger(locationId ?? ''),
    queryFn: () => fetchLocationLedger(locationId!),
    enabled: Boolean(locationId),
    refetchInterval: 2000,
  });
}

export function useToggleBatchStatus(locationId: string | null) {
  const qc = useQueryClient();

  return useMutation({
    mutationFn: ({ batchId, targetStatus }: { batchId: string; targetStatus: BatchStatus }) =>
      updateBatchStatus(batchId, {
        status: targetStatus,
        notes: targetStatus === 'HOLD' ? 'Quarantined via Rack Inspector' : 'Released via Rack Inspector',
      }),
    onSuccess: async () => {
      const targetLocationId = locationId;
      await Promise.all([
        qc.invalidateQueries({ queryKey: ['locations'] }),
        qc.invalidateQueries({ queryKey: rackMapKeys.summary }),
        ...(targetLocationId
          ? [
              qc.invalidateQueries({ queryKey: rackMapKeys.batches(targetLocationId) }),
              qc.invalidateQueries({ queryKey: rackMapKeys.ledger(targetLocationId) }),
            ]
          : []),
      ]);
    },
  });
}
