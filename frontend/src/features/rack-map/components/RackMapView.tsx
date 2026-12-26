import { useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import {
  AlertTriangle,
  ArrowRight,
  Flame,
  PackagePlus,
  RefreshCw,
  RotateCcw,
  ServerCrash,
  ShieldAlert,
} from 'lucide-react';
import type { LocationRackSummary } from '../../../types/api';
import type { AppRoute } from '../../../components/layout/AppShell';
import { cn } from '../../../lib/cn';
import { formatApiError } from '../../../lib/error-i18n';
import { useUrlSearchParams } from '../../../lib/use-url-params';
import { Badge } from '../../../components/ui/Badge';
import { Button } from '../../../components/ui/Button';
import { Card } from '../../../components/ui/Card';
import { Skeleton } from '../../../components/ui/Skeleton';
import { OutboundDetailDrawer } from '../../operations/components/OutboundDetailDrawer';
import { ReceivePutawayModal } from '../../operations/components/ReceivePutawayModal';
import { useInventorySummary, useLocations } from '../hooks/useRackMap';
import { CapacityBreakdownDrawer } from './CapacityBreakdownDrawer';
import { KpiStrip, type RackQuickFilter } from './KpiStrip';
import { RackCard } from './RackCard';
import { RackInspectorDrawer } from './RackInspectorDrawer';
import { ReservedUnitsDrawer } from './ReservedUnitsDrawer';

const ZONES = ['ALL', 'ZN-A', 'ZN-B', 'ZN-C'] as const;
type ZoneFilter = (typeof ZONES)[number];

function parseZone(raw: string | null): ZoneFilter {
  if (raw && (ZONES as readonly string[]).includes(raw)) {
    return raw as ZoneFilter;
  }
  return 'ALL';
}

function parseQuickFilter(raw: string | null): RackQuickFilter | null {
  if (raw === 'hold' || raw === 'expiry') {
    return raw;
  }
  return null;
}

interface RackMapViewProps {
  onNavigate?: (route: AppRoute) => void;
}

export function RackMapView({ onNavigate }: RackMapViewProps) {
  const { t } = useTranslation();
  const [params, updateParams] = useUrlSearchParams();
  const selectedZone = parseZone(params.get('zone'));
  const activeFilter = parseQuickFilter(params.get('filter'));

  const [inspectedLocation, setInspectedLocation] = useState<LocationRackSummary | null>(null);
  const [receiveOpen, setReceiveOpen] = useState(false);
  const [capacityDrawerOpen, setCapacityDrawerOpen] = useState(false);
  const [reservedDrawerOpen, setReservedDrawerOpen] = useState(false);
  const [inspectedOrderId, setInspectedOrderId] = useState<string | null>(null);

  const zoneParam = selectedZone === 'ALL' ? undefined : selectedZone;
  const locationsQuery = useLocations(zoneParam);
  const summaryQuery = useInventorySummary();

  const filteredLocations = useMemo(() => {
    const items = locationsQuery.data ?? [];
    if (activeFilter === 'hold') {
      return items.filter((loc) => loc.hold_batch_count > 0);
    }
    if (activeFilter === 'expiry') {
      return items.filter((loc) => loc.expired_count > 0 || loc.near_expiry_count > 0);
    }
    return items;
  }, [locationsQuery.data, activeFilter]);

  const groupedByZone = useMemo(() => {
    const groups = new Map<string, LocationRackSummary[]>();
    for (const loc of filteredLocations) {
      const list = groups.get(loc.zone) ?? [];
      list.push(loc);
      groups.set(loc.zone, list);
    }
    return Array.from(groups.entries()).sort(([a], [b]) => a.localeCompare(b));
  }, [filteredLocations]);

  const setZone = (zone: ZoneFilter) => {
    updateParams({ zone: zone === 'ALL' ? null : zone });
  };

  const toggleQuickFilter = (filter: RackQuickFilter) => {
    updateParams({ filter: activeFilter === filter ? null : filter });
  };

  const clearQuickFilter = () => {
    updateParams({ filter: null });
  };

  const clearAllFilters = () => {
    updateParams({ zone: null, filter: null });
  };

  const hasAnyFilter = selectedZone !== 'ALL' || activeFilter !== null;
  const emptyMessage =
    activeFilter === 'hold'
      ? t('rackMap.emptyHoldBins')
      : activeFilter === 'expiry'
        ? t('rackMap.emptyExpiryBins')
        : t('rackMap.emptyBins');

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
            <PackagePlus className="h-4 w-4 shrink-0" aria-hidden="true" />
            {t('operations.receive.openAction')}
          </Button>
          <div className="flex flex-wrap items-center gap-1.5" role="group" aria-label={t('rackMap.zoneFilter')}>
            {ZONES.map((zone) => {
              const active = selectedZone === zone;
              return (
                <button
                  key={zone}
                  type="button"
                  aria-pressed={active}
                  onClick={() => setZone(zone)}
                  className={cn(
                    'min-h-10 sm:min-h-8 rounded-md border px-2.5 py-1 text-xs font-medium transition-colors cursor-pointer focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--accent-primary)]',
                    active
                      ? 'border-[var(--accent-primary)] bg-[var(--accent-primary)] text-[var(--accent-primary-fg)]'
                      : 'border-[var(--border-subtle)] bg-[var(--bg-surface)] text-[var(--text-secondary)] hover:bg-[var(--bg-surface-hover)]',
                  )}
                >
                  {zone === 'ALL' ? t('common.allZones') : t('common.zone', { zone })}
                </button>
              );
            })}
            {hasAnyFilter ? (
              <Button size="sm" variant="ghost" onClick={clearAllFilters}>
                <RotateCcw className="h-3.5 w-3.5" aria-hidden="true" />
                {t('common.clearFilters')}
              </Button>
            ) : null}
          </div>
        </div>
      </div>

      {onNavigate ? (
        <div className="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface-elevated)] px-3 py-2 text-xs">
          <div className="flex flex-wrap items-center gap-1.5 text-[var(--text-secondary)]">
            <span className="font-semibold text-[var(--text-primary)]">
              {t('rackMap.quickStartLabel')}
            </span>
            <span>{t('rackMap.quickStartInspect')}</span>
          </div>
          <div className="flex flex-wrap items-center gap-1.5">
            <Button size="sm" variant="secondary" onClick={() => onNavigate('operations')}>
              {t('rackMap.quickStartOperations')}
              <ArrowRight className="h-3.5 w-3.5" aria-hidden="true" />
            </Button>
            <Button size="sm" variant="secondary" onClick={() => onNavigate('chaos-lab')}>
              <Flame className="h-3.5 w-3.5 text-[var(--status-warning)]" aria-hidden="true" />
              {t('rackMap.quickStartChaos')}
            </Button>
          </div>
        </div>
      ) : null}

      <KpiStrip
        summary={summaryQuery.data}
        loading={summaryQuery.isLoading}
        error={summaryQuery.isError ? summaryQuery.error : undefined}
        onRetry={() => void summaryQuery.refetch()}
        activeFilter={activeFilter}
        onOpenCapacityBreakdown={() => setCapacityDrawerOpen(true)}
        onToggleFilter={toggleQuickFilter}
        onOpenReservedUnits={() => setReservedDrawerOpen(true)}
      />

      <div className="flex flex-wrap items-center gap-x-4 gap-y-1.5 text-[11px] text-[var(--text-secondary)]">
        <span className="inline-flex items-center gap-1.5">
          <span className="h-2.5 w-2.5 rounded-full bg-[var(--status-normal)]" aria-hidden="true" />
          {t('rackMap.legendNormal')}
        </span>
        <span className="inline-flex items-center gap-1.5">
          <span className="h-2.5 w-2.5 rounded-full bg-[var(--status-warning)]" aria-hidden="true" />
          {t('rackMap.legendWarning')}
        </span>
        <span className="inline-flex items-center gap-1.5">
          <span className="h-2.5 w-2.5 rounded-full bg-[var(--status-critical)]" aria-hidden="true" />
          {t('rackMap.legendCritical')}
        </span>
        <span className="inline-flex items-center gap-1.5">
          <span className="h-2.5 w-2.5 rounded-full bg-[var(--status-hold)]" aria-hidden="true" />
          {t('rackMap.legendHold')}
        </span>
        <span className="inline-flex items-center gap-1.5">
          <AlertTriangle className="h-3 w-3 text-[var(--status-warning)]" aria-hidden="true" />
          {t('rackMap.legendExpiry')}
        </span>
      </div>

      {activeFilter ? (
        <div
          role="status"
          className={cn(
            'flex flex-wrap items-center justify-between gap-2 rounded-lg border px-3 py-2 text-xs',
            activeFilter === 'hold'
              ? 'border-[var(--status-hold)]/35 bg-[var(--status-hold-bg)]/40 text-[var(--text-primary)]'
              : 'border-[var(--status-warning)]/35 bg-[var(--status-warning-bg)]/40 text-[var(--text-primary)]',
          )}
        >
          <div className="flex flex-wrap items-center gap-2 min-w-0">
            {activeFilter === 'hold' ? (
              <ShieldAlert className="h-4 w-4 shrink-0 text-[var(--status-hold)]" aria-hidden="true" />
            ) : (
              <AlertTriangle
                className="h-4 w-4 shrink-0 text-[var(--status-warning)]"
                aria-hidden="true"
              />
            )}
            <span className="font-medium">
              {activeFilter === 'hold'
                ? t('rackMap.activeFilterHold', { count: filteredLocations.length })
                : t('rackMap.activeFilterExpiry', { count: filteredLocations.length })}
            </span>
            {selectedZone !== 'ALL' ? (
              <Badge tone="neutral" className="font-mono">
                {t('common.zone', { zone: selectedZone })}
              </Badge>
            ) : null}
          </div>
          <Button size="sm" variant="secondary" onClick={clearQuickFilter}>
            <RotateCcw className="h-3.5 w-3.5" aria-hidden="true" />
            {t('common.clearFilters')}
          </Button>
        </div>
      ) : null}

      {locationsQuery.isError && locationsQuery.data ? (
        <div
          role="status"
          className="flex items-center gap-2 rounded-lg border border-[var(--status-warning)]/35 bg-[var(--status-warning-bg)] px-3 py-2 text-xs text-[var(--status-warning)]"
        >
          <AlertTriangle className="h-4 w-4 shrink-0" aria-hidden="true" />
          {t('rackMap.staleNotice')}
        </div>
      ) : null}

      {locationsQuery.isError && !locationsQuery.data ? (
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
        <Card className="p-8 text-center space-y-3">
          <p className="text-sm text-[var(--text-muted)]">{emptyMessage}</p>
          {hasAnyFilter ? (
            <Button size="sm" variant="secondary" onClick={clearAllFilters}>
              <RotateCcw className="h-3.5 w-3.5" aria-hidden="true" />
              {t('common.clearFilters')}
            </Button>
          ) : null}
        </Card>
      ) : (
        <div className="space-y-6">
          {groupedByZone.map(([zone, bins]) => {
            const avgOccupancy =
              bins.length > 0
                ? bins.reduce((sum, item) => sum + item.occupancy_pct, 0) / bins.length
                : 0;
            const criticalCount = bins.filter((item) => item.capacity_alert === 'CRITICAL').length;

            return (
              <section key={zone} aria-label={t('common.zone', { zone })} className="space-y-2.5">
                <div className="flex flex-wrap items-center justify-between gap-2 border-b border-[var(--border-subtle)] pb-1.5">
                  <h2 className="font-mono text-xs font-semibold uppercase tracking-wider text-[var(--text-secondary)]">
                    {t('common.zone', { zone })}
                  </h2>
                  <div className="flex items-center gap-2">
                    <span className="font-mono text-[11px] text-[var(--text-muted)] tabular-nums">
                      {t('rackMap.zoneSummary', {
                        bins: bins.length,
                        avg: avgOccupancy.toFixed(0),
                      })}
                    </span>
                    {criticalCount > 0 ? (
                      <Badge tone="critical" className="font-mono tabular-nums">
                        {t('rackMap.zoneCriticalCount', { count: criticalCount })}
                      </Badge>
                    ) : null}
                  </div>
                </div>
                <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-3">
                  {bins.map((loc) => (
                    <RackCard key={loc.id} location={loc} onSelect={setInspectedLocation} />
                  ))}
                </div>
              </section>
            );
          })}
        </div>
      )}

      <CapacityBreakdownDrawer
        open={capacityDrawerOpen}
        summary={summaryQuery.data}
        onClose={() => setCapacityDrawerOpen(false)}
        onSelectLocation={(loc) => {
          setCapacityDrawerOpen(false);
          setInspectedLocation(loc);
        }}
      />

      <ReservedUnitsDrawer
        open={reservedDrawerOpen}
        totalReservedUnits={summaryQuery.data?.total_reserved_units}
        onClose={() => setReservedDrawerOpen(false)}
        onSelectOrder={(orderId) => {
          setReservedDrawerOpen(false);
          setInspectedOrderId(orderId);
        }}
        onOpenOperations={onNavigate ? () => onNavigate('operations') : undefined}
      />

      <RackInspectorDrawer
        location={inspectedLocation}
        onClose={() => setInspectedLocation(null)}
      />

      <OutboundDetailDrawer
        orderId={inspectedOrderId}
        onClose={() => setInspectedOrderId(null)}
      />

      <ReceivePutawayModal open={receiveOpen} onClose={() => setReceiveOpen(false)} />
    </div>
  );
}
