import { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Ban, CheckCircle2, MapPin, PackageCheck, Truck } from 'lucide-react';
import type { OutboundAllocationStatus } from '../../../types/api';
import { formatDateTimeWIB, formatDateWIB } from '../../../lib/date-wib';
import { formatApiError } from '../../../lib/error-i18n';
import { Badge, type BadgeTone } from '../../../components/ui/Badge';
import { Button } from '../../../components/ui/Button';
import { Dialog } from '../../../components/ui/Dialog';
import { InlineAlert } from '../../../components/ui/InlineAlert';
import { Skeleton } from '../../../components/ui/Skeleton';
import {
  useCancelOutboundOrder,
  useDispatchOutboundOrder,
  useOutboundOrderDetail,
  usePickOutboundOrder,
} from '../hooks/useOperations';
import { orderStatusToneMap } from './orderStatusTone';

const allocationStatusToneMap: Record<OutboundAllocationStatus, BadgeTone> = {
  RESERVED: 'warning',
  PICKED: 'accent',
  DISPATCHED: 'normal',
  RELEASED: 'neutral',
};

interface OutboundDetailDrawerProps {
  orderId: string | null;
  onClose: () => void;
}

export function OutboundDetailDrawer({ orderId, onClose }: OutboundDetailDrawerProps) {
  const { t, i18n } = useTranslation();
  const locale = i18n.language === 'id' ? 'id-ID' : 'en-GB';

  const detailQuery = useOutboundOrderDetail(orderId);
  const pickMutation = usePickOutboundOrder();
  const dispatchMutation = useDispatchOutboundOrder();
  const cancelMutation = useCancelOutboundOrder();

  const [feedback, setFeedback] = useState<{ tone: 'error' | 'success'; message: string } | null>(
    null,
  );
  const [confirmCancelOpen, setConfirmCancelOpen] = useState(false);
  const [cancelError, setCancelError] = useState<string | null>(null);

  useEffect(() => {
    setFeedback(null);
    setConfirmCancelOpen(false);
    setCancelError(null);
  }, [orderId]);

  const order = detailQuery.data;

  const handlePick = async () => {
    if (!order) return;
    setFeedback(null);
    try {
      const updated = await pickMutation.mutateAsync(order.id);
      const msg = t('operations.outbound.pickSuccessToast', { orderNo: updated.order_no });
      setFeedback({ tone: 'success', message: msg });
    } catch (err) {
      setFeedback({ tone: 'error', message: formatApiError(err, t) });
    }
  };

  const handleDispatch = async () => {
    if (!order) return;
    setFeedback(null);
    try {
      const updated = await dispatchMutation.mutateAsync(order.id);
      const msg = t('operations.outbound.dispatchSuccessToast', {
        orderNo: updated.order_no,
        tracking: updated.tracking_number ?? '—',
      });
      setFeedback({ tone: 'success', message: msg });
    } catch (err) {
      setFeedback({ tone: 'error', message: formatApiError(err, t) });
    }
  };

  const handleConfirmCancel = async () => {
    if (!order) return;
    setCancelError(null);
    setFeedback(null);
    try {
      const updated = await cancelMutation.mutateAsync(order.id);
      setConfirmCancelOpen(false);
      const msg = t('operations.outbound.cancelSuccessToast', { orderNo: updated.order_no });
      setFeedback({ tone: 'success', message: msg });
    } catch (err) {
      setCancelError(formatApiError(err, t));
    }
  };

  const canPick = order?.status === 'ALLOCATED';
  const canDispatch = order?.status === 'PICKED';
  const canCancel = order?.status === 'ALLOCATED' || order?.status === 'PICKED';

  return (
    <>
      <Dialog
        open={Boolean(orderId)}
        onClose={onClose}
        variant="drawer"
        title={order ? order.order_no : t('operations.outbound.detailTitle')}
        subtitle={
          order
            ? `${t('operations.outbound.createdAt')}: ${formatDateTimeWIB(order.created_at, locale)}`
            : undefined
        }
        closeLabel={t('common.close')}
      >
        {detailQuery.isLoading ? (
          <div className="space-y-3">
            <Skeleton className="h-20 w-full" />
            <Skeleton className="h-32 w-full" />
            <Skeleton className="h-32 w-full" />
          </div>
        ) : detailQuery.isError ? (
          <InlineAlert tone="error" message={formatApiError(detailQuery.error, t)} />
        ) : order ? (
          <div className="space-y-5">
            <div className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface-elevated)] p-3.5 space-y-2.5">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <Badge tone={orderStatusToneMap[order.status]}>
                  {t(`operations.outbound.status.${order.status}`)}
                </Badge>
                <span className="font-mono text-xs text-[var(--text-secondary)] tabular-nums">
                  {t('operations.outbound.progressBrief', {
                    picked: order.total_picked,
                    allocated: order.total_allocated,
                    requested: order.total_requested,
                  })}
                </span>
              </div>

              {order.tracking_number ? (
                <div className="flex items-center justify-between rounded-md border border-[var(--status-normal)]/30 bg-[var(--status-normal-bg)] px-2.5 py-1.5 text-xs">
                  <span className="inline-flex items-center gap-1.5 font-medium text-[var(--status-normal)]">
                    <CheckCircle2 className="h-3.5 w-3.5" aria-hidden="true" />
                    {t('operations.outbound.trackingLabel')}
                  </span>
                  <span className="font-mono font-semibold text-[var(--text-primary)]">
                    {order.tracking_number}
                  </span>
                </div>
              ) : null}

              {canPick || canDispatch || canCancel ? (
                <div className="flex flex-wrap items-center gap-2 pt-1">
                  {canPick ? (
                    <Button
                      size="sm"
                      variant="primary"
                      loading={pickMutation.isPending}
                      onClick={() => void handlePick()}
                    >
                      <PackageCheck className="h-3.5 w-3.5" aria-hidden="true" />
                      {t('operations.outbound.scanPackAction')}
                    </Button>
                  ) : null}
                  {canDispatch ? (
                    <Button
                      size="sm"
                      variant="primary"
                      loading={dispatchMutation.isPending}
                      onClick={() => void handleDispatch()}
                    >
                      <Truck className="h-3.5 w-3.5" aria-hidden="true" />
                      {t('operations.outbound.dispatchAction')}
                    </Button>
                  ) : null}
                  {canCancel ? (
                    <Button
                      size="sm"
                      variant="danger"
                      loading={cancelMutation.isPending}
                      onClick={() => {
                        setCancelError(null);
                        setConfirmCancelOpen(true);
                      }}
                    >
                      <Ban className="h-3.5 w-3.5" aria-hidden="true" />
                      {t('operations.outbound.cancelAction')}
                    </Button>
                  ) : null}
                </div>
              ) : null}
            </div>

            {feedback ? <InlineAlert tone={feedback.tone} message={feedback.message} /> : null}

            <section className="space-y-3" aria-label={t('operations.outbound.allocationsTitle')}>
              <h3 className="text-xs font-semibold uppercase tracking-wider text-[var(--text-secondary)]">
                {t('operations.outbound.allocationsTitle')}
              </h3>

              {order.items.map((item) => (
                <div
                  key={item.id}
                  className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] overflow-hidden"
                >
                  <div className="flex items-center justify-between gap-2 border-b border-[var(--border-subtle)] bg-[var(--bg-surface-elevated)] px-3 py-2">
                    <div className="min-w-0">
                      <span className="font-mono text-xs font-semibold">{item.sku}</span>
                      <p className="text-[11px] text-[var(--text-secondary)] truncate">
                        {item.product_name}
                      </p>
                    </div>
                    <span className="font-mono text-xs font-semibold tabular-nums shrink-0">
                      {item.qty_picked}/{item.qty_allocated}/{item.qty_requested} {t('common.pcs')}
                    </span>
                  </div>

                  <div className="divide-y divide-[var(--border-subtle)]">
                    {item.allocations.map((alloc) => (
                      <div
                        key={alloc.id}
                        className="flex flex-wrap items-center justify-between gap-2 px-3 py-2 text-xs"
                      >
                        <div className="space-y-0.5">
                          <div className="flex items-center gap-1.5">
                            <MapPin
                              className="h-3.5 w-3.5 text-[var(--accent-primary)] shrink-0"
                              aria-hidden="true"
                            />
                            <span className="font-mono font-semibold">{alloc.location_code}</span>
                            <Badge tone={allocationStatusToneMap[alloc.status]}>
                              {t(`operations.outbound.allocationStatus.${alloc.status}`)}
                            </Badge>
                          </div>
                          <div className="text-[11px] text-[var(--text-secondary)] font-mono">
                            {alloc.batch_no} ·{' '}
                            {alloc.expiry_date
                              ? formatDateWIB(alloc.expiry_date, locale)
                              : t('inspector.nonPerishable')}
                          </div>
                        </div>

                        <div className="font-mono text-xs font-semibold tabular-nums">
                          {alloc.qty_picked} / {alloc.qty_allocated} {t('common.pcs')}
                        </div>
                      </div>
                    ))}
                  </div>
                </div>
              ))}
            </section>
          </div>
        ) : null}
      </Dialog>

      <Dialog
        open={confirmCancelOpen}
        onClose={() => {
          setCancelError(null);
          setConfirmCancelOpen(false);
        }}
        title={t('operations.outbound.cancelConfirmTitle')}
        subtitle={order?.order_no}
        closeLabel={t('common.close')}
        footer={
          <div className="flex items-center justify-end gap-2">
            <Button
              variant="secondary"
              onClick={() => {
                setCancelError(null);
                setConfirmCancelOpen(false);
              }}
            >
              {t('common.cancel')}
            </Button>
            <Button
              variant="danger"
              loading={cancelMutation.isPending}
              onClick={() => void handleConfirmCancel()}
            >
              <Ban className="h-4 w-4" aria-hidden="true" />
              {t('operations.outbound.confirmCancelSubmit')}
            </Button>
          </div>
        }
      >
        <div className="space-y-3">
          {cancelError ? <InlineAlert tone="error" message={cancelError} /> : null}
          {order ? (
            <div className="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface-elevated)] px-3 py-2 text-xs">
              <Badge tone={orderStatusToneMap[order.status]}>
                {t(`operations.outbound.status.${order.status}`)}
              </Badge>
              <span className="font-mono tabular-nums text-[var(--text-secondary)]">
                {t('operations.outbound.cancelSummary', {
                  allocated: order.total_allocated,
                  lines: order.items.length,
                })}
              </span>
            </div>
          ) : null}
          <p className="text-sm text-[var(--text-secondary)]">
            {t('operations.outbound.cancelConfirmBody', { orderNo: order?.order_no ?? '' })}
          </p>
        </div>
      </Dialog>
    </>
  );
}
