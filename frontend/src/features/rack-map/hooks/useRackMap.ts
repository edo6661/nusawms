import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import {
  fetchInventorySummary,
  fetchLocationBatches,
  fetchLocationLedger,
  fetchLocations,
  updateBatchStatus,
} from '../api/rackMapApi';
import type { BatchStatus } from '../../../types/api';

export const rackMapKeys = {
  locations: (zone?: string) => ['locations', zone ?? 'ALL'] as const,
  summary: ['inventory-summary'] as const,
  batches: (locationId: string) => ['location-batches', locationId] as const,
  ledger: (locationId: string) => ['location-ledger', locationId] as const,
};

export function useLocations(zone?: string) {
  return useQuery({
    queryKey: rackMapKeys.locations(zone),
    queryFn: () => fetchLocations(zone),
    refetchInterval: 2000,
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
