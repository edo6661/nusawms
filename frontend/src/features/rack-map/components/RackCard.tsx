import { useTranslation } from 'react-i18next';
import { AlertTriangle, ChevronRight, ShieldAlert } from 'lucide-react';
import type { CapacityAlertLevel, LocationRackSummary } from '../../../types/api';
import { cn } from '../../../lib/cn';
import { Badge } from '../../../components/ui/Badge';

interface RackCardProps {
  location: LocationRackSummary;
  onSelect: (location: LocationRackSummary) => void;
}

const cardSurfaceTone: Record<CapacityAlertLevel, string> = {
  NORMAL: 'border-[var(--border-subtle)] bg-[var(--bg-surface)]',
  WARNING: 'border-[var(--status-warning)]/45 bg-[var(--status-warning-bg)]/20',
  CRITICAL: 'border-[var(--status-critical)]/50 bg-[var(--status-critical-bg)]/25',
};

const barColors: Record<CapacityAlertLevel, string> = {
  NORMAL: 'bg-[var(--status-normal)]',
  WARNING: 'bg-[var(--status-warning)]',
  CRITICAL: 'bg-[var(--status-critical)]',
};

const pctColors: Record<CapacityAlertLevel, string> = {
  NORMAL: 'text-[var(--status-normal)]',
  WARNING: 'text-[var(--status-warning)]',
  CRITICAL: 'text-[var(--status-critical)]',
};

export function RackCard({ location, onSelect }: RackCardProps) {
  const { t } = useTranslation();
  const clampedPct = Math.min(100, Math.max(0, location.occupancy_pct));

  return (
    <button
      type="button"
      onClick={() => onSelect(location)}
      className={cn(
        'group flex w-full flex-col justify-start text-left rounded-lg border p-3.5 transition-[color,background-color,border-color,transform] duration-150 active:scale-[0.99] motion-reduce:active:scale-100 cursor-pointer',
        'hover:border-[var(--accent-primary)] hover:bg-[var(--bg-surface-hover)] focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--accent-primary)]',
        cardSurfaceTone[location.capacity_alert],
      )}
    >
      <div className="flex items-start justify-between gap-2">
        <div className="min-w-0">
          <div className="flex items-center gap-1.5">
            <span className="font-mono text-sm font-semibold tracking-tight text-[var(--text-primary)] truncate">
              {location.code}
            </span>
            {location.capacity_alert === 'CRITICAL' ? (
              <Badge tone="critical" className="text-[10px]">
                {t('rackMap.alertCritical')}
              </Badge>
            ) : location.capacity_alert === 'WARNING' ? (
              <Badge tone="warning" className="text-[10px]">
                {t('rackMap.alertWarning')}
              </Badge>
            ) : null}
          </div>
          <div className="mt-0.5 text-[11px] text-[var(--text-muted)]">
            {location.location_type === 'PACKING'
              ? t('rackMap.typePacking')
              : t('rackMap.typeStorage')}
          </div>
        </div>
        <div className="flex items-center gap-1 shrink-0">
          <span
            className={cn(
              'font-mono text-xs font-semibold tabular-nums',
              pctColors[location.capacity_alert],
            )}
          >
            {location.occupancy_pct.toFixed(0)}%
          </span>
          <ChevronRight
            className="h-3.5 w-3.5 text-[var(--text-muted)] transition-transform duration-150 group-hover:translate-x-0.5 group-hover:text-[var(--accent-primary)] motion-reduce:transform-none"
            aria-hidden="true"
          />
        </div>
      </div>

      <div className="mt-2.5 h-2 w-full overflow-hidden rounded-full bg-[var(--bg-surface-elevated)] border border-[var(--border-subtle)]">
        <div
          className={cn('h-full rounded-full transition-all duration-300', barColors[location.capacity_alert])}
          style={{ width: `${clampedPct}%` }}
        />
      </div>

      <div className="mt-2 flex items-center justify-between text-[11px] text-[var(--text-secondary)] tabular-nums font-mono">
        <span>
          {t('rackMap.occupancy', {
            current: location.current_occupancy,
            max: location.max_capacity,
          })}
        </span>
        <span>
          {t(
            location.active_batch_count === 1 ? 'rackMap.batchesCountOne' : 'rackMap.batchesCount',
            { count: location.active_batch_count },
          )}
        </span>
      </div>

      {(location.hold_batch_count > 0 ||
        location.expired_count > 0 ||
        location.near_expiry_count > 0) && (
        <div className="mt-2.5 flex flex-wrap gap-1.5">
          {location.hold_batch_count > 0 && (
            <Badge tone="hold">
              <ShieldAlert className="h-3 w-3" aria-hidden="true" />
              {t('rackMap.holdCount', { count: location.hold_batch_count })}
            </Badge>
          )}
          {location.expired_count > 0 && (
            <Badge tone="critical">
              <AlertTriangle className="h-3 w-3" aria-hidden="true" />
              {t('rackMap.expiredBadge', { count: location.expired_count })}
            </Badge>
          )}
          {location.near_expiry_count > 0 && (
            <Badge tone="warning">
              <AlertTriangle className="h-3 w-3" aria-hidden="true" />
              {t('rackMap.nearExpiryBadge', { count: location.near_expiry_count })}
            </Badge>
          )}
        </div>
      )}
    </button>
  );
}
