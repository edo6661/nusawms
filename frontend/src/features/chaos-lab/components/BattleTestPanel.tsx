import { useState } from 'react';
import { CheckCircle2, Flame, ShieldCheck, Timer } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { formatApiError } from '../../../lib/error-i18n';
import type { BattleTestResult } from '../../../types/api';
import { Badge } from '../../../components/ui/Badge';
import { Button } from '../../../components/ui/Button';
import { Card } from '../../../components/ui/Card';
import { InlineAlert } from '../../../components/ui/InlineAlert';
import { useToast } from '../../../components/ui/Toast';
import { useRunBattleTest } from '../hooks/useChaosLab';
import { useCooldownTimer } from '../hooks/useCooldownTimer';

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
      pushToast(
        'success',
        t('chaosLab.battle.toastSuccess', {
          succeeded: res.succeeded,
          rejected: res.rejected_conflict,
        }),
      );
    } catch (err) {
      cooldown.syncFromError(err);
      setErrorMsg(formatApiError(err, t));
    }
  };

  const isDisabled = battleMutation.isPending || cooldown.secondsLeft > 0;

  return (
    <Card className="p-4 sm:p-5 space-y-4">
      <div className="flex flex-col sm:flex-row sm:items-start sm:justify-between gap-3">
        <div className="space-y-1">
          <div className="flex flex-wrap items-center gap-2">
            <h2 className="text-sm font-semibold text-[var(--text-primary)]">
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

        <div className="flex items-center gap-2 shrink-0">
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
          >
            <Flame className="h-4 w-4" aria-hidden="true" />
            {cooldown.secondsLeft > 0
              ? t('chaosLab.battle.ctaCooldown', { seconds: cooldown.secondsLeft })
              : t('chaosLab.battle.cta')}
          </Button>
        </div>
      </div>

      {errorMsg ? <InlineAlert tone="error" message={errorMsg} /> : null}

      {lastResult ? (
        <div className="space-y-3">
          <div className="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-[var(--status-normal)]/30 bg-[var(--status-normal-bg)] px-3 py-2">
            <span className="inline-flex items-center gap-1.5 text-xs font-medium text-[var(--status-normal)]">
              <CheckCircle2 className="h-4 w-4 shrink-0" aria-hidden="true" />
              {t('chaosLab.battle.proofBanner')}
            </span>
            <span className="text-[11px] font-mono tabular-nums text-[var(--status-normal)]">
              {lastResult.total_requests} req · {lastResult.duration_ms} ms
            </span>
          </div>

          <div className="grid grid-cols-2 sm:grid-cols-3 lg:grid-cols-6 gap-2.5">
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
              label={t('chaosLab.battle.metricOversell')}
              value={lastResult.oversell}
              tone={lastResult.oversell === 0 ? 'normal' : 'critical'}
            />
            <MetricCell
              label={t('chaosLab.battle.metricDeadlocks')}
              value={lastResult.deadlocks}
              tone={lastResult.deadlocks === 0 ? 'normal' : 'critical'}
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
          <p className="inline-flex items-center gap-1.5 text-xs text-[var(--text-secondary)]">
            <ShieldCheck className="h-4 w-4 text-[var(--accent-primary)]" aria-hidden="true" />
            {t('chaosLab.battle.emptyHint')}
          </p>
        </div>
      )}
    </Card>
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
      <p className={`mt-1 text-lg font-semibold font-mono tabular-nums ${metricToneClass[tone]}`}>
        {value}
      </p>
    </div>
  );
}
