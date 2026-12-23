import { useState } from 'react';
import { Activity, Radio, RefreshCw, ShieldAlert, Timer } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { formatApiError } from '../../../lib/error-i18n';
import type {
  CircuitBreakerProbeResult,
  CircuitBreakerState,
  CourierChaosMode,
} from '../../../types/api';
import { Badge, type BadgeTone } from '../../../components/ui/Badge';
import { Button } from '../../../components/ui/Button';
import { Card } from '../../../components/ui/Card';
import { InlineAlert } from '../../../components/ui/InlineAlert';
import { Skeleton } from '../../../components/ui/Skeleton';
import { useToast } from '../../../components/ui/useToast';
import {
  useCircuitBreakerStatus,
  useProbeCircuitBreaker,
  useSetCircuitBreakerMode,
} from '../hooks/useChaosLab';

const stateTone: Record<CircuitBreakerState, BadgeTone> = {
  CLOSED: 'normal',
  HALF_OPEN: 'warning',
  OPEN: 'critical',
};

const MODES: CourierChaosMode[] = ['HEALTHY', 'ERROR', 'DELAY_5S'];

function formatCountdown(totalSeconds: number): string {
  const mins = Math.floor(totalSeconds / 60);
  const secs = totalSeconds % 60;
  return `${String(mins).padStart(2, '0')}:${String(secs).padStart(2, '0')}`;
}

export function CircuitBreakerPanel() {
  const { t } = useTranslation();
  const { pushToast } = useToast();
  const statusQuery = useCircuitBreakerStatus();
  const setModeMutation = useSetCircuitBreakerMode();
  const probeMutation = useProbeCircuitBreaker();

  const [lastProbe, setLastProbe] = useState<CircuitBreakerProbeResult | null>(null);
  const [probeError, setProbeError] = useState<string | null>(null);

  const breaker = statusQuery.data;

  const handleModeChange = async (mode: CourierChaosMode) => {
    setProbeError(null);
    try {
      await setModeMutation.mutateAsync(mode);
      pushToast(
        'success',
        t('chaosLab.breaker.modeChanged', { mode: t(`chaosLab.breaker.modes.${mode}`) }),
      );
    } catch (err) {
      setProbeError(formatApiError(err, t));
    }
  };

  const handleProbe = async () => {
    setProbeError(null);
    setLastProbe(null);
    try {
      const res = await probeMutation.mutateAsync();
      setLastProbe(res);
      pushToast('success', t('chaosLab.breaker.probeOk', { tracking: res.tracking_number }));
    } catch (err) {
      setProbeError(formatApiError(err, t));
    }
  };

  return (
    <Card className="p-4 sm:p-5 space-y-4">
      <div className="flex flex-col sm:flex-row sm:items-start sm:justify-between gap-3">
        <div className="space-y-1">
          <div className="flex flex-wrap items-center gap-2">
            <h2 className="text-sm font-semibold text-[var(--text-primary)]">
              {t('chaosLab.breaker.title')}
            </h2>
            {breaker ? (
              <Badge tone={stateTone[breaker.state]} className="font-mono">
                <Activity className="h-3 w-3" aria-hidden="true" />
                {breaker.state}
              </Badge>
            ) : null}
            {breaker && breaker.mode !== 'HEALTHY' && breaker.auto_revert_in_seconds > 0 ? (
              <Badge tone="warning" className="tabular-nums">
                <Timer className="h-3 w-3" aria-hidden="true" />
                {t('chaosLab.breaker.autoRevert', {
                  time: formatCountdown(breaker.auto_revert_in_seconds),
                })}
              </Badge>
            ) : null}
          </div>
          <p className="text-xs text-[var(--text-secondary)]">
            {t('chaosLab.breaker.description')}
          </p>
          <p className="text-[11px] text-[var(--text-muted)]">
            {t('chaosLab.breaker.stateHint')}
          </p>
        </div>

        <Button
          variant="secondary"
          size="md"
          loading={probeMutation.isPending}
          disabled={statusQuery.isLoading || statusQuery.isError}
          onClick={handleProbe}
          className="shrink-0 w-full sm:w-auto"
        >
          <Radio className="h-4 w-4 shrink-0" aria-hidden="true" />
          {t('chaosLab.breaker.probeCta')}
        </Button>
      </div>

      {statusQuery.isLoading ? (
        <div className="grid grid-cols-2 sm:grid-cols-4 gap-2.5">
          {[0, 1, 2, 3].map((i) => (
            <Skeleton key={i} className="h-16 w-full" />
          ))}
        </div>
      ) : statusQuery.isError ? (
        <div className="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-[var(--status-critical)]/30 bg-[var(--status-critical-bg)] px-3.5 py-2.5">
          <InlineAlert
            tone="error"
            message={formatApiError(statusQuery.error, t)}
            className="border-0 bg-transparent p-0"
          />
          <Button size="sm" variant="secondary" onClick={() => void statusQuery.refetch()}>
            <RefreshCw className="h-3.5 w-3.5" aria-hidden="true" />
            {t('common.retry')}
          </Button>
        </div>
      ) : breaker ? (
        <>
          <div className="space-y-2">
            <p className="text-[11px] font-semibold uppercase tracking-wider text-[var(--text-secondary)]">
              {t('chaosLab.breaker.modeSelectorLabel')}
            </p>
            <div
              className="flex flex-wrap gap-2"
              role="group"
              aria-label={t('chaosLab.breaker.modeSelectorLabel')}
            >
              {MODES.map((mode) => {
                const active = breaker.mode === mode;
                return (
                  <Button
                    key={mode}
                    size="sm"
                    aria-pressed={active}
                    variant={active ? (mode === 'HEALTHY' ? 'primary' : 'danger') : 'secondary'}
                    disabled={setModeMutation.isPending}
                    onClick={() => handleModeChange(mode)}
                  >
                    {mode !== 'HEALTHY' ? (
                      <ShieldAlert className="h-3.5 w-3.5 shrink-0" aria-hidden="true" />
                    ) : null}
                    {t(`chaosLab.breaker.modes.${mode}`)}
                  </Button>
                );
              })}
            </div>
          </div>

          <div className="grid grid-cols-2 sm:grid-cols-4 gap-2.5">
            <CounterBox label={t('chaosLab.breaker.countRequests')} value={breaker.counts.requests} />
            <CounterBox
              label={t('chaosLab.breaker.countSuccesses')}
              value={breaker.counts.total_successes}
              tone="normal"
            />
            <CounterBox
              label={t('chaosLab.breaker.countFailures')}
              value={breaker.counts.total_failures}
              tone={breaker.counts.total_failures > 0 ? 'critical' : 'neutral'}
            />
            <CounterBox
              label={t('chaosLab.breaker.countStreak')}
              value={`${breaker.counts.consecutive_successes} / ${breaker.counts.consecutive_failures}`}
              tone={breaker.counts.consecutive_failures > 0 ? 'warning' : 'neutral'}
            />
          </div>
        </>
      ) : null}

      {probeError ? <InlineAlert tone="error" message={probeError} /> : null}

      {lastProbe ? (
        <div
          role="status"
          className="rounded-lg border border-[var(--status-normal)]/30 bg-[var(--status-normal-bg)] px-3 py-2 text-xs text-[var(--status-normal)] flex flex-wrap items-center justify-between gap-2"
        >
          <span>
            {t('chaosLab.breaker.probeSuccessBanner', {
              tracking: lastProbe.tracking_number,
            })}
          </span>
          <span className="font-mono tabular-nums">{lastProbe.latency_ms} ms</span>
        </div>
      ) : null}
    </Card>
  );
}

function CounterBox({
  label,
  value,
  tone = 'neutral',
}: {
  label: string;
  value: number | string;
  tone?: 'neutral' | 'normal' | 'warning' | 'critical';
}) {
  const valueClass =
    tone === 'normal'
      ? 'text-[var(--status-normal)]'
      : tone === 'warning'
        ? 'text-[var(--status-warning)]'
        : tone === 'critical'
          ? 'text-[var(--status-critical)]'
          : 'text-[var(--text-primary)]';

  return (
    <div className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface-elevated)] p-2.5">
      <p className="text-[11px] text-[var(--text-secondary)] truncate">{label}</p>
      <p className={`mt-1 text-base font-semibold font-mono tabular-nums ${valueClass}`}>
        {value}
      </p>
    </div>
  );
}
