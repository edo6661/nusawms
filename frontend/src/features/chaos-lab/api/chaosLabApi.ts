import { apiRequest, type ApiResult } from '../../../lib/api-client';
import type {
  BattleTestResult,
  CircuitBreakerProbeResult,
  CircuitBreakerStatus,
  CourierChaosMode,
  DeadLetterEvent,
  DeadLetterEventStatus,
  PoisonPillResponse,
  ReplayDlqResponse,
} from '../../../types/api';

export async function runBattleTest(): Promise<BattleTestResult> {
  const res = await apiRequest<BattleTestResult>('/chaos/battle-test', {
    method: 'POST',
  });
  return res.data;
}

export async function fetchCircuitBreakerStatus(): Promise<CircuitBreakerStatus> {
  const res = await apiRequest<CircuitBreakerStatus>('/chaos/circuit-breaker');
  return res.data;
}

export async function setCircuitBreakerMode(
  mode: CourierChaosMode,
): Promise<CircuitBreakerStatus> {
  const res = await apiRequest<CircuitBreakerStatus>('/chaos/circuit-breaker/mode', {
    method: 'POST',
    body: JSON.stringify({ mode }),
  });
  return res.data;
}

export async function probeCircuitBreaker(): Promise<CircuitBreakerProbeResult> {
  const res = await apiRequest<CircuitBreakerProbeResult>('/chaos/circuit-breaker/probe', {
    method: 'POST',
  });
  return res.data;
}

export async function fetchDlqEvents(params?: {
  status?: DeadLetterEventStatus | '';
  page?: number;
  limit?: number;
}): Promise<ApiResult<DeadLetterEvent[]>> {
  const qs = new URLSearchParams();
  if (params?.status) qs.set('status', params.status);
  qs.set('page', String(params?.page ?? 1));
  qs.set('limit', String(params?.limit ?? 10));
  return apiRequest<DeadLetterEvent[]>(`/chaos/dlq?${qs.toString()}`);
}

export async function triggerPoisonPill(): Promise<PoisonPillResponse> {
  const res = await apiRequest<PoisonPillResponse>('/chaos/dlq/poison-pill', {
    method: 'POST',
  });
  return res.data;
}

export async function replayDlqEvent(id: string): Promise<ReplayDlqResponse> {
  const res = await apiRequest<ReplayDlqResponse>(
    `/chaos/dlq/${encodeURIComponent(id)}/replay`,
    { method: 'POST' },
  );
  return res.data;
}
