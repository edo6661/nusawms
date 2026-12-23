import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import type { CourierChaosMode, DeadLetterEventStatus } from '../../../types/api';
import { rackMapKeys } from '../../rack-map/hooks/useRackMap';
import { operationsKeys } from '../../operations/hooks/useOperations';
import {
  fetchCircuitBreakerStatus,
  fetchDlqEvents,
  probeCircuitBreaker,
  replayDlqEvent,
  runBattleTest,
  setCircuitBreakerMode,
  triggerPoisonPill,
} from '../api/chaosLabApi';

const CHAOS_POLL_INTERVAL_MS = 2000;

export const chaosLabKeys = {
  circuitBreaker: ['chaos', 'circuit-breaker'] as const,
  dlq: (status: string, page: number, limit: number) =>
    ['chaos', 'dlq', status || 'ALL', page, limit] as const,
};

export function useCircuitBreakerStatus() {
  return useQuery({
    queryKey: chaosLabKeys.circuitBreaker,
    queryFn: fetchCircuitBreakerStatus,
    refetchInterval: CHAOS_POLL_INTERVAL_MS,
  });
}

export function useDlqEvents(params: {
  status?: DeadLetterEventStatus | '';
  page: number;
  limit?: number;
}) {
  const status = params.status ?? '';
  const limit = params.limit ?? 10;
  return useQuery({
    queryKey: chaosLabKeys.dlq(status, params.page, limit),
    queryFn: () => fetchDlqEvents({ status, page: params.page, limit }),
    refetchInterval: CHAOS_POLL_INTERVAL_MS,
  });
}

export function useRunBattleTest() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: runBattleTest,
    onSuccess: async () => {
      await Promise.all([
        qc.invalidateQueries({ queryKey: ['locations'] }),
        qc.invalidateQueries({ queryKey: rackMapKeys.summary }),
        qc.invalidateQueries({ queryKey: operationsKeys.products }),
        qc.invalidateQueries({ queryKey: ['outbound-orders'] }),
        qc.invalidateQueries({ queryKey: ['ledger'] }),
      ]);
    },
  });
}

export function useSetCircuitBreakerMode() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (mode: CourierChaosMode) => setCircuitBreakerMode(mode),
    onSuccess: (data) => {
      qc.setQueryData(chaosLabKeys.circuitBreaker, data);
    },
  });
}

export function useProbeCircuitBreaker() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: probeCircuitBreaker,
    onSuccess: (data) => {
      qc.setQueryData(chaosLabKeys.circuitBreaker, data.breaker);
    },
    onError: async () => {
      await qc.invalidateQueries({ queryKey: chaosLabKeys.circuitBreaker });
    },
  });
}

export function useTriggerPoisonPill() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: triggerPoisonPill,
    onSuccess: async () => {
      await qc.invalidateQueries({ queryKey: ['chaos', 'dlq'] });
    },
  });
}

export function useReplayDlqEvent() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => replayDlqEvent(id),
    onSuccess: async () => {
      await qc.invalidateQueries({ queryKey: ['chaos', 'dlq'] });
    },
  });
}
