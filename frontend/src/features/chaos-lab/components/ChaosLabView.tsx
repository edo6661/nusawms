import { ExternalLink, Gauge } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { getBackendRootUrl } from '../../../lib/api-client';
import { BattleTestPanel } from './BattleTestPanel';
import { CircuitBreakerPanel } from './CircuitBreakerPanel';
import { DlqInspectorPanel } from './DlqInspectorPanel';

export function ChaosLabView() {
  const { t } = useTranslation();
  const metricsHref = `${getBackendRootUrl()}/metrics`;

  return (
    <div className="space-y-5">
      <div className="flex flex-col gap-3 sm:flex-row sm:items-end sm:justify-between">
        <div>
          <h1 className="text-lg sm:text-xl font-semibold tracking-tight text-[var(--text-primary)]">
            {t('chaosLab.title')}
          </h1>
          <p className="mt-0.5 text-xs sm:text-sm text-[var(--text-secondary)]">
            {t('chaosLab.subtitle')}
          </p>
        </div>

        <a
          href={metricsHref}
          target="_blank"
          rel="noopener noreferrer"
          aria-label={t('chaosLab.metricsAriaLabel')}
          className="inline-flex min-h-10 sm:min-h-8 shrink-0 items-center justify-center gap-1.5 self-start sm:self-auto rounded-md border border-[var(--border-strong)] bg-[var(--bg-surface)] px-2.5 py-1.5 text-xs font-medium text-[var(--text-primary)] transition-[color,background-color,border-color,transform] duration-150 hover:bg-[var(--bg-surface-hover)] active:scale-[0.98] motion-reduce:active:scale-100 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--accent-primary)]"
        >
          <Gauge className="h-3.5 w-3.5 shrink-0 text-[var(--accent-primary)]" aria-hidden="true" />
          <span className="font-mono">{t('chaosLab.metricsLink')}</span>
          <ExternalLink className="h-3 w-3 shrink-0 text-[var(--text-muted)]" aria-hidden="true" />
        </a>
      </div>

      <BattleTestPanel />
      <CircuitBreakerPanel />
      <DlqInspectorPanel />
    </div>
  );
}
