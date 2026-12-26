import { useState } from 'react';
import { AlertCircle, CheckCircle2, Flame, ShieldCheck, Timer } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { cn } from '../../../lib/cn';
import { formatApiError } from '../../../lib/error-i18n';
import type { BattleTestResult } from '../../../types/api';
import { Badge } from '../../../components/ui/Badge';
import { Button } from '../../../components/ui/Button';
import { Card } from '../../../components/ui/Card';
import { InlineAlert } from '../../../components/ui/InlineAlert';
import { useToast } from '../../../components/ui/useToast';
import { useRunBattleTest } from '../hooks/useChaosLab';
import { useCooldownTimer } from '../hooks/useCooldownTimer';

function isClean(res: BattleTestResult): boolean {
  return res.succeeded > 0 && res.oversell === 0 && res.deadlocks === 0 && res.unexpected_errors === 0;
}

export function BattleTestPanel() {
  const { t } = useTranslation();
  const { pushToast } = useToast();
  const battleMutation = useRunBattleTest();
  const cooldown = useCooldownTimer();

  const [lastResult, setLastResult] = useState<BattleTestResult | null>(null);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);

  const handleRun = async () => {
    setErrorMsg(null);
    try {
      const res = await battleMutation.mutateAsync();
      setLastResult(res);
      cooldown.start(res.cooldown_seconds || 10);
      if (isClean(res)) {
        pushToast(
          'success',
          t('chaosLab.battle.toastSuccess', {
            succeeded: res.succeeded,
            rejected: res.rejected_conflict,
          }),
        );
      } else {
        pushToast('error', t('chaosLab.battle.toastFailed'));
      }
    } catch (err) {
      cooldown.syncFromError(err);
      setErrorMsg(formatApiError(err, t));
    }
  };

  const isDisabled = battleMutation.isPending || cooldown.secondsLeft > 0;
  const invariantsPassed =
    lastResult !== null && isClean(lastResult);
  const totalRequests = lastResult ? Math.max(1, lastResult.total_requests) : 1;
  const allocatedPct = lastResult ? Math.min(100, (lastResult.succeeded / totalRequests) * 100) : 0;
  const rejectedPct = lastResult
    ? Math.min(100 - allocatedPct, (lastResult.rejected_conflict / totalRequests) * 100)
    : 0;

  return (
    <Card className="p-4 sm:p-5 space-y-4 border-[var(--border-strong)]">
      <div className="flex flex-col lg:flex-row lg:items-start lg:justify-between gap-3">
        <div className="space-y-1">
          <div className="flex flex-wrap items-center gap-2">
            <h2 className="text-sm sm:text-base font-semibold text-[var(--text-primary)]">
              {t('chaosLab.battle.title')}
            </h2>
            <Badge tone="accent" className="font-mono">
              SKU-BATTLE-001
            </Badge>
          </div>
          <p className="text-xs text-[var(--text-secondary)] max-w-2xl">
            {t('chaosLab.battle.description')}
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-2 shrink-0">
          {cooldown.secondsLeft > 0 ? (
            <Badge tone="warning" className="tabular-nums">
              <Timer className="h-3.5 w-3.5" aria-hidden="true" />
              {t('chaosLab.cooldownBadge', { seconds: cooldown.secondsLeft })}
            </Badge>
          ) : null}
          <Button
            variant="primary"
            size="md"
            loading={battleMutation.isPending}
            disabled={isDisabled}
            onClick={handleRun}
            className="w-full sm:w-auto"
          >
            <Flame className="h-4 w-4 shrink-0" aria-hidden="true" />
            {cooldown.secondsLeft > 0
              ? t('chaosLab.battle.ctaCooldown', { seconds: cooldown.secondsLeft })
              : t('chaosLab.battle.cta')}
          </Button>
        </div>
      </div>

      {errorMsg ? <InlineAlert tone="error" message={errorMsg} /> : null}

      {lastResult ? (
        <div className="space-y-3.5">
          <div
            role={invariantsPassed ? 'status' : 'alert'}
            className={cn(
              'flex flex-wrap items-center justify-between gap-2 rounded-lg border px-3.5 py-2.5',
              invariantsPassed
                ? 'border-[var(--status-normal)]/35 bg-[var(--status-normal-bg)] text-[var(--status-normal)]'
                : 'border-[var(--status-critical)]/35 bg-[var(--status-critical-bg)] text-[var(--status-critical)]',
            )}
          >
            <span className="inline-flex items-center gap-1.5 text-xs font-semibold">
              {invariantsPassed ? (
                <CheckCircle2 className="h-4 w-4 shrink-0" aria-hidden="true" />
              ) : (
                <AlertCircle className="h-4 w-4 shrink-0" aria-hidden="true" />
              )}
              {invariantsPassed
                ? t('chaosLab.battle.proofBanner')
                : t('chaosLab.battle.proofBannerFailed', {
                    oversell: lastResult.oversell,
                    deadlocks: lastResult.deadlocks,
                    unexpected: lastResult.unexpected_errors,
                  })}
            </span>
            <span className="text-[11px] font-mono tabular-nums font-semibold">
              {lastResult.total_requests} req · {lastResult.duration_ms} ms
            </span>
          </div>

          <div className="space-y-1.5">
            <div className="flex flex-wrap items-center justify-between gap-2 text-[11px] font-mono tabular-nums">
              <span className="font-semibold text-[var(--status-normal)]">
                {t('chaosLab.battle.barAllocated', { count: lastResult.succeeded })}
              </span>
              <span className="font-semibold text-[var(--status-warning)]">
                {t('chaosLab.battle.barRejected', { count: lastResult.rejected_conflict })}
              </span>
            </div>
            <div className="flex h-2.5 w-full overflow-hidden rounded-full border border-[var(--border-subtle)] bg-[var(--bg-surface-elevated)]">
              <div
                className="h-full bg-[var(--status-normal)] transition-all duration-300"
                style={{ width: `${allocatedPct}%` }}
              />
              <div
                className="h-full bg-[var(--status-warning)] transition-all duration-300"
                style={{ width: `${rejectedPct}%` }}
              />
            </div>
          </div>

          <div className="grid grid-cols-2 gap-2.5">
            <InvariantTile
              label={t('chaosLab.battle.metricOversell')}
              value={lastResult.oversell}
              ok={lastResult.oversell === 0}
            />
            <InvariantTile
              label={t('chaosLab.battle.metricDeadlocks')}
              value={lastResult.deadlocks}
              ok={lastResult.deadlocks === 0}
            />
          </div>

          <div className="grid grid-cols-2 sm:grid-cols-4 gap-2.5">
            <MetricCell
              label={t('chaosLab.battle.metricSucceeded')}
              value={lastResult.succeeded}
              tone="normal"
            />
            <MetricCell
              label={t('chaosLab.battle.metricRejected')}
              value={lastResult.rejected_conflict}
              tone="warning"
            />
            <MetricCell
              label={t('chaosLab.battle.metricFinalStock')}
              value={lastResult.final_available}
              tone="neutral"
            />
            <MetricCell
              label={t('chaosLab.battle.metricDuration')}
              value={`${lastResult.duration_ms} ms`}
              tone="accent"
            />
          </div>
        </div>
      ) : (
        <div className="rounded-lg border border-dashed border-[var(--border-subtle)] bg-[var(--bg-surface-elevated)] px-4 py-5 text-center">
          <p className="inline-flex items-center justify-center gap-1.5 text-xs text-[var(--text-secondary)]">
            <ShieldCheck className="h-4 w-4 shrink-0 text-[var(--accent-primary)]" aria-hidden="true" />
            {t('chaosLab.battle.emptyHint')}
          </p>
        </div>
      )}
    </Card>
  );
}

function InvariantTile({ label, value, ok }: { label: string; value: number; ok: boolean }) {
  return (
    <div
      className={cn(
        'flex items-center justify-between rounded-lg border px-3.5 py-2.5',
        ok
          ? 'border-[var(--status-normal)]/30 bg-[var(--status-normal-bg)]/50'
          : 'border-[var(--status-critical)]/40 bg-[var(--status-critical-bg)]',
      )}
    >
      <span className="text-xs font-semibold text-[var(--text-primary)]">{label}</span>
      <span
        className={cn(
          'text-xl font-bold font-mono tabular-nums',
          ok ? 'text-[var(--status-normal)]' : 'text-[var(--status-critical)]',
        )}
      >
        {value}
      </span>
    </div>
  );
}

interface MetricCellProps {
  label: string;
  value: number | string;
  tone: 'normal' | 'warning' | 'critical' | 'accent' | 'neutral';
}

const metricToneClass: Record<MetricCellProps['tone'], string> = {
  normal: 'text-[var(--status-normal)]',
  warning: 'text-[var(--status-warning)]',
  critical: 'text-[var(--status-critical)]',
  accent: 'text-[var(--accent-primary)]',
  neutral: 'text-[var(--text-primary)]',
};

function MetricCell({ label, value, tone }: MetricCellProps) {
  return (
    <div className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface-elevated)] p-3">
      <p className="text-[11px] font-medium text-[var(--text-secondary)] truncate">{label}</p>
      <p className={`mt-1 text-base font-semibold font-mono tabular-nums ${metricToneClass[tone]}`}>
        {value}
      </p>
    </div>
  );
}
