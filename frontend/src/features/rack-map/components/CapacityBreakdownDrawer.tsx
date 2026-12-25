import { useMemo } from 'react';
import { useTranslation } from 'react-i18next';
import { ChevronRight, Layers, RefreshCw, Warehouse } from 'lucide-react';
import type {
  CapacityAlertLevel,
  InventorySummary,
  LocationRackSummary,
} from '../../../types/api';
import { cn } from '../../../lib/cn';
import { formatApiError } from '../../../lib/error-i18n';
import { Badge } from '../../../components/ui/Badge';
import { Button } from '../../../components/ui/Button';
import { Dialog } from '../../../components/ui/Dialog';
import { InlineAlert } from '../../../components/ui/InlineAlert';
import { Skeleton } from '../../../components/ui/Skeleton';
import { useLocations } from '../hooks/useRackMap';

interface CapacityBreakdownDrawerProps {
  open: boolean;
  summary?: InventorySummary;
  onClose: () => void;
  onSelectLocation: (location: LocationRackSummary) => void;
}

const barTone: Record<CapacityAlertLevel, string> = {
  NORMAL: 'bg-[var(--status-normal)]',
  WARNING: 'bg-[var(--status-warning)]',
  CRITICAL: 'bg-[var(--status-critical)]',
};

const pctTone: Record<CapacityAlertLevel, string> = {
  NORMAL: 'text-[var(--status-normal)]',
  WARNING: 'text-[var(--status-warning)]',
  CRITICAL: 'text-[var(--status-critical)]',
};

const rowHighlightTone: Record<CapacityAlertLevel, string> = {
  NORMAL: 'border-[var(--border-subtle)] bg-[var(--bg-surface)]',
  WARNING: 'border-[var(--status-warning)]/45 bg-[var(--status-warning-bg)]/20',
  CRITICAL: 'border-[var(--status-critical)]/50 bg-[var(--status-critical-bg)]/25',
};

function getAlertLevel(pct: number): CapacityAlertLevel {
  if (pct >= 90) return 'CRITICAL';
  if (pct >= 70) return 'WARNING';
  return 'NORMAL';
}

export function CapacityBreakdownDrawer({
  open,
  summary,
  onClose,
  onSelectLocation,
}: CapacityBreakdownDrawerProps) {
  const { t } = useTranslation();
  const locationsQuery = useLocations(undefined, open);

  const zoneBreakdown = useMemo(() => {
    const map = new Map<
      string,
      {
        zone: string;
        occupancy: number;
        capacity: number;
        binCount: number;
        highUsageCount: number;
      }
    >();

    for (const loc of locationsQuery.data ?? []) {
      const entry = map.get(loc.zone) ?? {
        zone: loc.zone,
        occupancy: 0,
        capacity: 0,
        binCount: 0,
        highUsageCount: 0,
      };
      entry.occupancy += loc.current_occupancy;
      entry.capacity += loc.max_capacity;
      entry.binCount += 1;
      if (loc.occupancy_pct >= 70) {
        entry.highUsageCount += 1;
      }
      map.set(loc.zone, entry);
    }

    return Array.from(map.values())
      .map((entry) => {
        const pct = entry.capacity > 0 ? (entry.occupancy / entry.capacity) * 100 : 0;
        return {
          ...entry,
          pct,
          alert: getAlertLevel(pct),
        };
      })
      .sort((a, b) => a.zone.localeCompare(b.zone));
  }, [locationsQuery.data]);

  const rankedBins = useMemo(() => {
    return [...(locationsQuery.data ?? [])].sort(
      (a, b) => b.occupancy_pct - a.occupancy_pct || a.code.localeCompare(b.code),
    );
  }, [locationsQuery.data]);

  const totalOccupancy =
    summary?.total_occupancy ??
    zoneBreakdown.reduce((acc, item) => acc + item.occupancy, 0);
  const totalCapacity =
    summary?.total_capacity ??
    zoneBreakdown.reduce((acc, item) => acc + item.capacity, 0);
  const totalLocations = summary?.total_locations ?? rankedBins.length;
  const utilizationPct =
    summary?.utilization_pct ??
    (totalCapacity > 0 ? (totalOccupancy / totalCapacity) * 100 : 0);
  const overallAlert = getAlertLevel(utilizationPct);
  const freeCapacity = Math.max(0, totalCapacity - totalOccupancy);

  return (
    <Dialog
      open={open}
      onClose={onClose}
      variant="drawer"
      title={t('kpi.capacityDrawer.title')}
      subtitle={t('kpi.capacityDrawer.subtitle')}
      closeLabel={t('common.close')}
    >
      <div className="space-y-5">
        <div className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface-elevated)] p-3.5">
          <div className="flex items-center justify-between gap-2 text-xs">
            <span className="font-medium text-[var(--text-secondary)]">
              {t('kpi.capacityDrawer.warehouseSummary')}
            </span>
            <span className={cn('font-mono text-sm font-semibold tabular-nums', pctTone[overallAlert])}>
              {utilizationPct.toFixed(1)}%
            </span>
          </div>
          <div className="mt-2 h-2 w-full overflow-hidden rounded-full border border-[var(--border-subtle)] bg-[var(--bg-canvas)]">
            <div
              className={cn('h-full rounded-full transition-all duration-300', barTone[overallAlert])}
              style={{ width: `${Math.min(100, Math.max(0, utilizationPct))}%` }}
            />
          </div>
          <div className="mt-2 flex flex-wrap items-center justify-between gap-2 text-[11px] text-[var(--text-muted)] tabular-nums font-mono">
            <span>
              {t('kpi.capacitySub', {
                occupancy: totalOccupancy,
                capacity: totalCapacity,
                locations: totalLocations,
              })}
            </span>
            <span>{t('inspector.availableCapacity', { count: freeCapacity })}</span>
          </div>
        </div>

        {locationsQuery.isError && !locationsQuery.data ? (
          <div className="space-y-2.5">
            <InlineAlert tone="error" message={formatApiError(locationsQuery.error, t)} />
            <Button size="sm" variant="secondary" onClick={() => void locationsQuery.refetch()}>
              <RefreshCw className="h-3.5 w-3.5" aria-hidden="true" />
              {t('common.retry')}
            </Button>
          </div>
        ) : locationsQuery.isLoading && !locationsQuery.data ? (
          <div className="space-y-3">
            <Skeleton className="h-24 w-full" />
            <Skeleton className="h-16 w-full" />
            <Skeleton className="h-16 w-full" />
          </div>
        ) : rankedBins.length === 0 ? (
          <div className="rounded-lg border border-dashed border-[var(--border-subtle)] p-6 text-center text-xs text-[var(--text-muted)]">
            {t('kpi.capacityDrawer.empty')}
          </div>
        ) : (
          <>
            <section aria-label={t('kpi.capacityDrawer.byZoneTitle')} className="space-y-2.5">
              <div className="flex items-center gap-2">
                <Warehouse className="h-4 w-4 text-[var(--text-secondary)]" aria-hidden="true" />
                <h3 className="text-xs font-semibold uppercase tracking-wider text-[var(--text-secondary)]">
                  {t('kpi.capacityDrawer.byZoneTitle')}
                </h3>
              </div>

              <div className="space-y-2">
                {zoneBreakdown.map((item) => (
                  <div
                    key={item.zone}
                    className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-3 space-y-1.5"
                  >
                    <div className="flex flex-wrap items-center justify-between gap-2 text-xs">
                      <div className="flex items-center gap-2">
                        <span className="font-mono font-semibold text-[var(--text-primary)]">
                          {t('common.zone', { zone: item.zone })}
                        </span>
                        <span className="font-mono text-[11px] text-[var(--text-muted)] tabular-nums">
                          {t('kpi.capacityDrawer.zoneBins', { count: item.binCount })}
                        </span>
                      </div>
                      <div className="flex items-center gap-2 font-mono tabular-nums">
                        <span className="text-[11px] text-[var(--text-secondary)]">
                          {item.occupancy} / {item.capacity} {t('common.pcs')}
                        </span>
                        <span className={cn('text-xs font-semibold', pctTone[item.alert])}>
                          {item.pct.toFixed(1)}%
                        </span>
                      </div>
                    </div>
                    <div className="h-2 w-full overflow-hidden rounded-full border border-[var(--border-subtle)] bg-[var(--bg-surface-elevated)]">
                      <div
                        className={cn(
                          'h-full rounded-full transition-all duration-300',
                          barTone[item.alert],
                        )}
                        style={{ width: `${Math.min(100, Math.max(0, item.pct))}%` }}
                      />
                    </div>
                  </div>
                ))}
              </div>
            </section>

            <section aria-label={t('kpi.capacityDrawer.rankedBinsTitle')} className="space-y-2.5">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <div className="flex items-center gap-2">
                  <Layers className="h-4 w-4 text-[var(--text-secondary)]" aria-hidden="true" />
                  <h3 className="text-xs font-semibold uppercase tracking-wider text-[var(--text-secondary)]">
                    {t('kpi.capacityDrawer.rankedBinsTitle')}
                  </h3>
                </div>
                <span className="text-[11px] text-[var(--text-muted)]">
                  {t('kpi.capacityDrawer.inspectHint')}
                </span>
              </div>

              <div className="space-y-2">
                {rankedBins.map((loc) => {
                  const clamped = Math.min(100, Math.max(0, loc.occupancy_pct));
                  return (
                    <button
                      key={loc.id}
                      type="button"
                      onClick={() => onSelectLocation(loc)}
                      className={cn(
                        'group w-full text-left rounded-lg border px-3 py-2.5 transition-[color,background-color,border-color,transform] duration-150 cursor-pointer active:scale-[0.99] motion-reduce:active:scale-100',
                        'hover:border-[var(--accent-primary)] hover:bg-[var(--bg-surface-hover)] focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--accent-primary)]',
                        rowHighlightTone[loc.capacity_alert],
                      )}
                    >
                      <div className="flex items-center justify-between gap-2">
                        <div className="flex flex-wrap items-center gap-1.5 min-w-0">
                          <span className="font-mono text-xs font-semibold text-[var(--text-primary)]">
                            {loc.code}
                          </span>
                          <span className="font-mono text-[11px] text-[var(--text-muted)]">
                            {loc.zone}
                          </span>
                          {loc.capacity_alert === 'CRITICAL' ? (
                            <Badge tone="critical" className="text-[10px]">
                              {t('rackMap.alertCritical')}
                            </Badge>
                          ) : loc.capacity_alert === 'WARNING' ? (
                            <Badge tone="warning" className="text-[10px]">
                              {t('rackMap.alertWarning')}
                            </Badge>
                          ) : null}
                        </div>

                        <div className="flex items-center gap-2 shrink-0">
                          <span className="font-mono text-[11px] text-[var(--text-secondary)] tabular-nums">
                            {loc.current_occupancy} / {loc.max_capacity} {t('common.pcs')}
                          </span>
                          <span
                            className={cn(
                              'font-mono text-xs font-semibold tabular-nums min-w-[3ch] text-right',
                              pctTone[loc.capacity_alert],
                            )}
                          >
                            {loc.occupancy_pct.toFixed(0)}%
                          </span>
                          <ChevronRight
                            className="h-3.5 w-3.5 text-[var(--text-muted)] transition-transform duration-150 group-hover:translate-x-0.5 group-hover:text-[var(--accent-primary)] motion-reduce:transform-none"
                            aria-hidden="true"
                          />
                        </div>
                      </div>

                      <div className="mt-2 h-1.5 w-full overflow-hidden rounded-full border border-[var(--border-subtle)] bg-[var(--bg-surface-elevated)]">
                        <div
                          className={cn(
                            'h-full rounded-full transition-all duration-300',
                            barTone[loc.capacity_alert],
                          )}
                          style={{ width: `${clamped}%` }}
                        />
                      </div>
                    </button>
                  );
                })}
              </div>
            </section>
          </>
        )}
      </div>
    </Dialog>
  );
}
