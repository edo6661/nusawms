import { useTranslation } from 'react-i18next';
import {
  AlertTriangle,
  ChevronRight,
  Filter,
  Gauge,
  Lock,
  PackageCheck,
  RefreshCw,
} from 'lucide-react';
import type { InventorySummary } from '../../../types/api';
import { cn } from '../../../lib/cn';
import { formatApiError } from '../../../lib/error-i18n';
import { Button } from '../../../components/ui/Button';
import { Card } from '../../../components/ui/Card';
import { InlineAlert } from '../../../components/ui/InlineAlert';
import { Skeleton } from '../../../components/ui/Skeleton';

export type RackQuickFilter = 'hold' | 'expiry';

interface KpiStripProps {
  summary?: InventorySummary;
  loading: boolean;
  error?: unknown;
  onRetry?: () => void;
  activeFilter: RackQuickFilter | null;
  onOpenCapacityBreakdown: () => void;
  onToggleFilter: (filter: RackQuickFilter) => void;
  onOpenReservedUnits: () => void;
}

export function KpiStrip({
  summary,
  loading,
  error,
  onRetry,
  activeFilter,
  onOpenCapacityBreakdown,
  onToggleFilter,
  onOpenReservedUnits,
}: KpiStripProps) {
  const { t } = useTranslation();

  if (loading && !summary) {
    return (
      <div className="grid grid-cols-2 lg:grid-cols-4 gap-3">
        {[0, 1, 2, 3].map((i) => (
          <Card key={i} className="p-3.5">
            <Skeleton className="h-3.5 w-24 mb-2" />
            <Skeleton className="h-7 w-16 mb-1.5" />
            <Skeleton className="h-3 w-32" />
          </Card>
        ))}
      </div>
    );
  }

  if (error && !summary) {
    return (
      <div className="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-[var(--status-critical)]/30 bg-[var(--status-critical-bg)] px-3.5 py-2.5">
        <InlineAlert
          tone="error"
          message={formatApiError(error, t)}
          className="border-0 bg-transparent p-0"
        />
        {onRetry ? (
          <Button size="sm" variant="secondary" onClick={onRetry}>
            <RefreshCw className="h-3.5 w-3.5" aria-hidden="true" />
            {t('common.retry')}
          </Button>
        ) : null}
      </div>
    );
  }

  const cards = [
    {
      id: 'capacity' as const,
      kind: 'drawer' as const,
      label: t('kpi.capacityUtilization'),
      value: `${(summary?.utilization_pct ?? 0).toFixed(1)}%`,
      sub: t('kpi.capacitySub', {
        occupancy: summary?.total_occupancy ?? 0,
        capacity: summary?.total_capacity ?? 0,
        locations: summary?.total_locations ?? 0,
      }),
      actionHint: t('kpi.actionCapacity'),
      icon: Gauge,
      toneClass: 'text-[var(--accent-primary)]',
      active: false,
      activeClass: '',
      activeIconClass: '',
      onClick: onOpenCapacityBreakdown,
    },
    {
      id: 'hold' as const,
      kind: 'filter' as const,
      label: t('kpi.activeBatches'),
      value: String(summary?.active_batches ?? 0),
      sub: t('kpi.holdSub', { count: summary?.hold_batches ?? 0 }),
      actionHint: t('kpi.actionHoldFilter'),
      icon: PackageCheck,
      toneClass: 'text-[var(--status-normal)]',
      active: activeFilter === 'hold',
      activeClass:
        'border-[var(--status-hold)] ring-2 ring-[var(--status-hold)]/25 bg-[var(--status-hold-bg)]/25',
      activeIconClass: 'text-[var(--status-hold)]',
      onClick: () => onToggleFilter('hold'),
    },
    {
      id: 'expiry' as const,
      kind: 'filter' as const,
      label: t('kpi.nearExpiryAlerts'),
      value: String(summary?.near_expiry_batches ?? 0),
      sub: t('kpi.expiredSub', { count: summary?.expired_batches ?? 0 }),
      actionHint: t('kpi.actionExpiryFilter'),
      icon: AlertTriangle,
      toneClass:
        (summary?.expired_batches ?? 0) > 0
          ? 'text-[var(--status-critical)]'
          : 'text-[var(--status-warning)]',
      active: activeFilter === 'expiry',
      activeClass:
        'border-[var(--status-warning)] ring-2 ring-[var(--status-warning)]/25 bg-[var(--status-warning-bg)]/25',
      activeIconClass: 'text-[var(--status-warning)]',
      onClick: () => onToggleFilter('expiry'),
    },
    {
      id: 'reserved' as const,
      kind: 'drawer' as const,
      label: t('kpi.reservedUnits'),
      value: `${summary?.total_reserved_units ?? 0}`,
      sub: t('kpi.reservedSub'),
      actionHint: t('kpi.actionReserved'),
      icon: Lock,
      toneClass: 'text-[var(--text-secondary)]',
      active: false,
      activeClass: '',
      activeIconClass: '',
      onClick: onOpenReservedUnits,
    },
  ];

  return (
    <div className="grid grid-cols-2 lg:grid-cols-4 gap-3">
      {cards.map((item) => {
        const Icon = item.icon;
        const isFilter = item.kind === 'filter';
        return (
          <button
            key={item.id}
            type="button"
            onClick={item.onClick}
            aria-pressed={isFilter ? item.active : undefined}
            aria-haspopup={!isFilter ? 'dialog' : undefined}
            className={cn(
              'group flex flex-col justify-between w-full text-left rounded-lg border p-3.5 transition-[color,background-color,border-color,box-shadow,transform] duration-150 cursor-pointer active:scale-[0.99] motion-reduce:active:scale-100',
              'focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--accent-primary)]',
              item.active
                ? item.activeClass
                : 'border-[var(--border-subtle)] bg-[var(--bg-surface)] hover:border-[var(--accent-primary)]/70 hover:bg-[var(--bg-surface-hover)] hover:shadow-sm',
            )}
          >
            <div>
              <div className="flex items-center justify-between gap-2">
                <span className="text-xs font-medium text-[var(--text-secondary)] truncate">
                  {item.label}
                </span>
                <Icon className={cn('h-4 w-4 shrink-0', item.toneClass)} aria-hidden="true" />
              </div>
              <div className="mt-1.5 text-xl sm:text-2xl font-semibold tracking-tight tabular-nums font-mono text-[var(--text-primary)]">
                {item.value}
              </div>
            </div>

            <div className="mt-0.5 flex items-end justify-between gap-1.5">
              <p className="min-w-0 text-[11px] leading-snug text-[var(--text-muted)] break-words tabular-nums">
                {item.sub}
              </p>
              {isFilter ? (
                <Filter
                  className={cn(
                    'h-3.5 w-3.5 shrink-0 transition-colors duration-150',
                    item.active
                      ? item.activeIconClass
                      : 'text-[var(--text-muted)] group-hover:text-[var(--accent-primary)]',
                  )}
                  aria-hidden="true"
                />
              ) : (
                <ChevronRight
                  className="h-3.5 w-3.5 shrink-0 text-[var(--text-muted)] transition-transform duration-150 group-hover:translate-x-0.5 group-hover:text-[var(--accent-primary)] motion-reduce:transform-none"
                  aria-hidden="true"
                />
              )}
            </div>
            <span className="sr-only"> — {item.actionHint}</span>
          </button>
        );
      })}
    </div>
  );
}
