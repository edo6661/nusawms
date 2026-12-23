import { useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { PackagePlus, RefreshCw, ServerCrash } from 'lucide-react';
import type { LocationRackSummary } from '../../../types/api';
import { cn } from '../../../lib/cn';
import { formatApiError } from '../../../lib/error-i18n';
import { Button } from '../../../components/ui/Button';
import { Card } from '../../../components/ui/Card';
import { Skeleton } from '../../../components/ui/Skeleton';
import { ReceivePutawayModal } from '../../operations/components/ReceivePutawayModal';
import { useInventorySummary, useLocations } from '../hooks/useRackMap';
import { KpiStrip } from './KpiStrip';
import { RackCard } from './RackCard';
import { RackInspectorDrawer } from './RackInspectorDrawer';

const ZONES = ['ALL', 'ZN-A', 'ZN-B', 'ZN-C'] as const;

export function RackMapView() {
  const { t } = useTranslation();
  const [selectedZone, setSelectedZone] = useState<(typeof ZONES)[number]>('ALL');
  const [inspectedLocation, setInspectedLocation] = useState<LocationRackSummary | null>(null);
  const [receiveOpen, setReceiveOpen] = useState(false);

  const zoneParam = selectedZone === 'ALL' ? undefined : selectedZone;
  const locationsQuery = useLocations(zoneParam);
  const summaryQuery = useInventorySummary();

  const groupedByZone = useMemo(() => {
    const groups = new Map<string, LocationRackSummary[]>();
    for (const loc of locationsQuery.data ?? []) {
      const list = groups.get(loc.zone) ?? [];
      list.push(loc);
      groups.set(loc.zone, list);
    }
    return Array.from(groups.entries()).sort(([a], [b]) => a.localeCompare(b));
  }, [locationsQuery.data]);

  return (
    <div className="space-y-5">
      <div className="flex flex-col gap-3 sm:flex-row sm:items-end sm:justify-between">
        <div>
          <h1 className="text-lg sm:text-xl font-semibold tracking-tight">{t('rackMap.title')}</h1>
          <p className="mt-0.5 text-xs sm:text-sm text-[var(--text-secondary)]">
            {t('rackMap.description')}
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <Button variant="primary" size="sm" onClick={() => setReceiveOpen(true)}>
            <PackagePlus className="h-4 w-4" aria-hidden="true" />
            {t('operations.receive.openAction')}
          </Button>
          <div className="flex flex-wrap items-center gap-1.5" role="group" aria-label={t('rackMap.zoneFilter')}>
            {ZONES.map((zone) => {
              const active = selectedZone === zone;
              return (
                <button
                  key={zone}
                  type="button"
                  onClick={() => setSelectedZone(zone)}
                  className={cn(
                    'rounded-md border px-2.5 py-1 text-xs font-medium transition-colors cursor-pointer',
                    active
                      ? 'border-[var(--accent-primary)] bg-[var(--accent-primary)] text-[var(--accent-primary-fg)]'
                      : 'border-[var(--border-subtle)] bg-[var(--bg-surface)] text-[var(--text-secondary)] hover:bg-[var(--bg-surface-hover)]',
                  )}
                >
                  {zone === 'ALL' ? t('common.allZones') : t('common.zone', { zone })}
                </button>
              );
            })}
          </div>
        </div>
      </div>

      <KpiStrip summary={summaryQuery.data} loading={summaryQuery.isLoading} />

      <div className="flex flex-wrap items-center gap-x-4 gap-y-1.5 text-[11px] text-[var(--text-secondary)]">
        <span className="inline-flex items-center gap-1.5">
          <span className="h-2.5 w-2.5 rounded-full bg-[var(--status-normal)]" />
          {t('rackMap.legendNormal')}
        </span>
        <span className="inline-flex items-center gap-1.5">
          <span className="h-2.5 w-2.5 rounded-full bg-[var(--status-warning)]" />
          {t('rackMap.legendWarning')}
        </span>
        <span className="inline-flex items-center gap-1.5">
          <span className="h-2.5 w-2.5 rounded-full bg-[var(--status-critical)]" />
          {t('rackMap.legendCritical')}
        </span>
        <span className="inline-flex items-center gap-1.5">
          <span className="h-2.5 w-2.5 rounded-full bg-[var(--status-hold)]" />
          {t('rackMap.legendHold')}
        </span>
      </div>

      {locationsQuery.isError ? (
        <Card className="p-6 text-center space-y-3">
          <ServerCrash className="mx-auto h-8 w-8 text-[var(--status-critical)]" aria-hidden="true" />
          <div>
            <h2 className="text-sm font-semibold">{t('rackMap.loadErrorTitle')}</h2>
            <p className="mt-1 text-xs text-[var(--text-secondary)]">
              {formatApiError(locationsQuery.error, t)} — {t('rackMap.loadErrorBody')}
            </p>
          </div>
          <Button
            variant="secondary"
            size="sm"
            onClick={() => {
              void locationsQuery.refetch();
              void summaryQuery.refetch();
            }}
          >
            <RefreshCw className="h-3.5 w-3.5" aria-hidden="true" />
            {t('common.retry')}
          </Button>
        </Card>
      ) : locationsQuery.isLoading && !locationsQuery.data ? (
        <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-3">
          {[0, 1, 2, 3, 4, 5].map((i) => (
            <Skeleton key={i} className="h-32 w-full" />
          ))}
        </div>
      ) : groupedByZone.length === 0 ? (
        <Card className="p-8 text-center text-sm text-[var(--text-muted)]">
          {t('rackMap.emptyBins')}
        </Card>
      ) : (
        <div className="space-y-6">
          {groupedByZone.map(([zone, bins]) => (
            <section key={zone} aria-label={t('common.zone', { zone })} className="space-y-2.5">
              <div className="flex items-center justify-between border-b border-[var(--border-subtle)] pb-1.5">
                <h2 className="font-mono text-xs font-semibold uppercase tracking-wider text-[var(--text-secondary)]">
                  {t('common.zone', { zone })}
                </h2>
                <span className="font-mono text-[11px] text-[var(--text-muted)] tabular-nums">
                  {bins.length}
                </span>
              </div>
              <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-3">
                {bins.map((loc) => (
                  <RackCard key={loc.id} location={loc} onSelect={setInspectedLocation} />
                ))}
              </div>
            </section>
          ))}
        </div>
      )}

      <RackInspectorDrawer
        location={inspectedLocation}
        onClose={() => setInspectedLocation(null)}
      />

      <ReceivePutawayModal open={receiveOpen} onClose={() => setReceiveOpen(false)} />
    </div>
  );
}
