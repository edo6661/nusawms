import { useTranslation } from 'react-i18next';
import { ArrowRight, ChevronRight, Lock, PackageOpen, RefreshCw } from 'lucide-react';
import { formatDateTimeWIB } from '../../../lib/date-wib';
import { formatApiError } from '../../../lib/error-i18n';
import { Badge } from '../../../components/ui/Badge';
import { Button } from '../../../components/ui/Button';
import { Dialog } from '../../../components/ui/Dialog';
import { InlineAlert } from '../../../components/ui/InlineAlert';
import { Skeleton } from '../../../components/ui/Skeleton';
import { orderStatusToneMap } from '../../operations/components/orderStatusTone';
import { useReservedOutboundOrders } from '../hooks/useRackMap';

interface ReservedUnitsDrawerProps {
  open: boolean;
  totalReservedUnits?: number;
  onClose: () => void;
  onSelectOrder: (orderId: string) => void;
  onOpenOperations?: () => void;
}

export function ReservedUnitsDrawer({
  open,
  totalReservedUnits,
  onClose,
  onSelectOrder,
  onOpenOperations,
}: ReservedUnitsDrawerProps) {
  const { t, i18n } = useTranslation();
  const locale = i18n.language === 'id' ? 'id-ID' : 'en-GB';
  const ordersQuery = useReservedOutboundOrders(open);

  const orders = ordersQuery.data ?? [];
  const calculatedReserved = orders.reduce((acc, order) => acc + order.total_allocated, 0);
  const displayedReserved = totalReservedUnits ?? calculatedReserved;

  return (
    <Dialog
      open={open}
      onClose={onClose}
      variant="drawer"
      title={t('kpi.reservedDrawer.title')}
      subtitle={t('kpi.reservedDrawer.subtitle')}
      closeLabel={t('common.close')}
      footer={
        onOpenOperations ? (
          <div className="flex flex-wrap items-center justify-between gap-2">
            <Button variant="secondary" size="sm" onClick={onClose}>
              {t('common.close')}
            </Button>
            <Button
              variant="primary"
              size="sm"
              onClick={() => {
                onClose();
                onOpenOperations();
              }}
            >
              {t('kpi.reservedDrawer.openOperations')}
              <ArrowRight className="h-3.5 w-3.5" aria-hidden="true" />
            </Button>
          </div>
        ) : undefined
      }
    >
      <div className="space-y-4">
        <div className="grid grid-cols-2 gap-2.5">
          <div className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface-elevated)] p-3">
            <div className="text-[11px] font-medium text-[var(--text-secondary)]">
              {t('kpi.reservedDrawer.totalUnitsLabel')}
            </div>
            <div className="mt-1 font-mono text-lg font-semibold tabular-nums text-[var(--text-primary)]">
              {displayedReserved} {t('common.pcs')}
            </div>
          </div>
          <div className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface-elevated)] p-3">
            <div className="text-[11px] font-medium text-[var(--text-secondary)]">
              {t('kpi.reservedDrawer.activeOrdersLabel')}
            </div>
            <div className="mt-1 font-mono text-lg font-semibold tabular-nums text-[var(--text-primary)]">
              {orders.length}
            </div>
          </div>
        </div>

        <section aria-label={t('kpi.reservedDrawer.listTitle')} className="space-y-2.5">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="flex items-center gap-2">
              <Lock className="h-4 w-4 text-[var(--text-secondary)]" aria-hidden="true" />
              <h3 className="text-xs font-semibold uppercase tracking-wider text-[var(--text-secondary)]">
                {t('kpi.reservedDrawer.listTitle')}
              </h3>
            </div>
            <span className="text-[11px] text-[var(--text-muted)]">
              {t('kpi.reservedDrawer.inspectHint')}
            </span>
          </div>

          {ordersQuery.isError && !ordersQuery.data ? (
            <div className="space-y-2.5">
              <InlineAlert tone="error" message={formatApiError(ordersQuery.error, t)} />
              <Button size="sm" variant="secondary" onClick={() => void ordersQuery.refetch()}>
                <RefreshCw className="h-3.5 w-3.5" aria-hidden="true" />
                {t('common.retry')}
              </Button>
            </div>
          ) : ordersQuery.isLoading && !ordersQuery.data ? (
            <div className="space-y-2.5">
              <Skeleton className="h-20 w-full" />
              <Skeleton className="h-20 w-full" />
              <Skeleton className="h-20 w-full" />
            </div>
          ) : orders.length === 0 ? (
            <div className="rounded-lg border border-dashed border-[var(--border-subtle)] p-6 text-center space-y-2">
              <PackageOpen
                className="mx-auto h-7 w-7 text-[var(--text-muted)]"
                aria-hidden="true"
              />
              <p className="text-xs text-[var(--text-muted)]">{t('kpi.reservedDrawer.empty')}</p>
            </div>
          ) : (
            <div className="space-y-2">
              {orders.map((order) => (
                <button
                  key={order.id}
                  type="button"
                  onClick={() => onSelectOrder(order.id)}
                  className="group w-full text-left rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-3.5 py-3 transition-[color,background-color,border-color,transform] duration-150 cursor-pointer hover:border-[var(--accent-primary)] hover:bg-[var(--bg-surface-hover)] active:scale-[0.99] motion-reduce:active:scale-100 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--accent-primary)]"
                >
                  <div className="flex items-start justify-between gap-2">
                    <div className="min-w-0 space-y-1">
                      <div className="flex flex-wrap items-center gap-1.5">
                        <span className="font-mono text-xs font-semibold text-[var(--text-primary)]">
                          {order.order_no}
                        </span>
                        <Badge tone={orderStatusToneMap[order.status]}>
                          {t(`operations.outbound.status.${order.status}`)}
                        </Badge>
                      </div>
                      <div className="text-[11px] text-[var(--text-muted)] tabular-nums">
                        {t('kpi.reservedDrawer.orderMeta', {
                          lines: order.item_count,
                          created: formatDateTimeWIB(order.created_at, locale),
                        })}
                      </div>
                    </div>

                    <div className="flex items-center gap-1.5 shrink-0">
                      <div className="text-right font-mono tabular-nums">
                        <div className="text-xs font-semibold text-[var(--text-primary)]">
                          {order.total_allocated} {t('common.pcs')}
                        </div>
                        <div className="text-[10px] text-[var(--text-muted)]">
                          {t('kpi.reservedDrawer.reservedLabel')}
                        </div>
                      </div>
                      <ChevronRight
                        className="h-3.5 w-3.5 text-[var(--text-muted)] transition-transform duration-150 group-hover:translate-x-0.5 group-hover:text-[var(--accent-primary)] motion-reduce:transform-none"
                        aria-hidden="true"
                      />
                    </div>
                  </div>
                </button>
              ))}
            </div>
          )}
        </section>
      </div>
    </Dialog>
  );
}
