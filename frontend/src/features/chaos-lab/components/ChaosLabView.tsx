import { useTranslation } from 'react-i18next';
import { BattleTestPanel } from './BattleTestPanel';
import { CircuitBreakerPanel } from './CircuitBreakerPanel';
import { DlqInspectorPanel } from './DlqInspectorPanel';

export function ChaosLabView() {
  const { t } = useTranslation();

  return (
    <div className="space-y-4">
      <div className="flex flex-col sm:flex-row sm:items-center sm:justify-between gap-2">
        <div>
          <h1 className="text-lg font-semibold tracking-tight text-[var(--text-primary)]">
            {t('chaosLab.title')}
          </h1>
          <p className="text-xs text-[var(--text-secondary)]">{t('chaosLab.subtitle')}</p>
        </div>
        <span className="inline-flex items-center gap-1.5 self-start sm:self-auto rounded-full border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2.5 py-1 text-[11px] text-[var(--text-secondary)]">
          <span
            className="h-1.5 w-1.5 rounded-full bg-[var(--status-normal)] animate-pulse"
            aria-hidden="true"
          />
          {t('chaosLab.pollingBadge')}
        </span>
      </div>

      <BattleTestPanel />
      <CircuitBreakerPanel />
      <DlqInspectorPanel />
    </div>
  );
}
