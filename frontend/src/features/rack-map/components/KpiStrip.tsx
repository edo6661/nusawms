import { useTranslation } from 'react-i18next';
import { AlertTriangle, Gauge, Lock, PackageCheck, RefreshCw } from 'lucide-react';
import type { InventorySummary } from '../../../types/api';
import { formatApiError } from '../../../lib/error-i18n';
import { Button } from '../../../components/ui/Button';
import { Card } from '../../../components/ui/Card';
import { InlineAlert } from '../../../components/ui/InlineAlert';
import { Skeleton } from '../../../components/ui/Skeleton';

interface KpiStripProps {
  summary?: InventorySummary;
  loading: boolean;
  error?: unknown;
  onRetry?: () => void;
}

export function KpiStrip({ summary, loading, error, onRetry }: KpiStripProps) {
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
      label: t('kpi.capacityUtilization'),
      value: `${(summary?.utilization_pct ?? 0).toFixed(1)}%`,
      sub: t('kpi.capacitySub', {
        occupancy: summary?.total_occupancy ?? 0,
        capacity: summary?.total_capacity ?? 0,
        locations: summary?.total_locations ?? 0,
      }),
      icon: Gauge,
      toneClass: 'text-[var(--accent-primary)]',
    },
    {
      label: t('kpi.activeBatches'),
      value: String(summary?.active_batches ?? 0),
      sub: t('kpi.holdSub', { count: summary?.hold_batches ?? 0 }),
      icon: PackageCheck,
      toneClass: 'text-[var(--status-normal)]',
    },
    {
      label: t('kpi.nearExpiryAlerts'),
      value: String(summary?.near_expiry_batches ?? 0),
      sub: t('kpi.expiredSub', { count: summary?.expired_batches ?? 0 }),
      icon: AlertTriangle,
      toneClass:
        (summary?.expired_batches ?? 0) > 0
          ? 'text-[var(--status-critical)]'
          : 'text-[var(--status-warning)]',
    },
    {
      label: t('kpi.reservedUnits'),
      value: `${summary?.total_reserved_units ?? 0}`,
      sub: t('kpi.reservedSub'),
      icon: Lock,
      toneClass: 'text-[var(--text-secondary)]',
    },
  ];

  return (
    <div className="grid grid-cols-2 lg:grid-cols-4 gap-3">
      {cards.map((item) => {
        const Icon = item.icon;
        return (
          <Card key={item.label} className="p-3.5">
            <div className="flex items-center justify-between gap-2">
              <span className="text-xs font-medium text-[var(--text-secondary)] truncate">
                {item.label}
              </span>
              <Icon className={`h-4 w-4 shrink-0 ${item.toneClass}`} aria-hidden="true" />
            </div>
            <div className="mt-1.5 text-xl sm:text-2xl font-semibold tracking-tight tabular-nums font-mono">
              {item.value}
            </div>
            <p className="mt-0.5 text-[11px] leading-snug text-[var(--text-muted)] break-words tabular-nums">
              {item.sub}
            </p>
          </Card>
        );
      })}
    </div>
  );
}
