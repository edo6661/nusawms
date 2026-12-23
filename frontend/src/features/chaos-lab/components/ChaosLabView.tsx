import { useTranslation } from 'react-i18next';
import { BattleTestPanel } from './BattleTestPanel';
import { CircuitBreakerPanel } from './CircuitBreakerPanel';
import { DlqInspectorPanel } from './DlqInspectorPanel';

export function ChaosLabView() {
  const { t } = useTranslation();

  return (
    <div className="space-y-5">
      <div>
        <h1 className="text-lg sm:text-xl font-semibold tracking-tight text-[var(--text-primary)]">
          {t('chaosLab.title')}
        </h1>
        <p className="mt-0.5 text-xs sm:text-sm text-[var(--text-secondary)]">
          {t('chaosLab.subtitle')}
        </p>
      </div>

      <BattleTestPanel />
      <CircuitBreakerPanel />
      <DlqInspectorPanel />
    </div>
  );
}
