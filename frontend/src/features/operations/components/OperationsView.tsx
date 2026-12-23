import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import {
  Ban,
  ClipboardList,
  Eye,
  History,
  PackageCheck,
  PackagePlus,
  Plus,
  Truck,
} from 'lucide-react';
import type { OutboundOrderStatus, OutboundOrderSummary } from '../../../types/api';
import { cn } from '../../../lib/cn';
import { formatDateTimeWIB } from '../../../lib/date-wib';
import { formatApiError } from '../../../lib/error-i18n';
import { useUrlSearchParams } from '../../../lib/use-url-params';
import { Badge } from '../../../components/ui/Badge';
import { Button } from '../../../components/ui/Button';
import { DataTable, type DataTableColumn } from '../../../components/ui/DataTable';
import { Dialog } from '../../../components/ui/Dialog';
import { IconButton } from '../../../components/ui/IconButton';
import { InlineAlert } from '../../../components/ui/InlineAlert';
import { useToast } from '../../../components/ui/Toast';
import { Tooltip } from '../../../components/ui/Tooltip';
import {
  useCancelOutboundOrder,
  useDispatchOutboundOrder,
  useOutboundOrders,
  usePickOutboundOrder,
} from '../hooks/useOperations';
import { CreateOutboundModal } from './CreateOutboundModal';
import { OutboundDetailDrawer } from './OutboundDetailDrawer';
import { orderStatusToneMap } from './orderStatusTone';
import { ReceivePutawayModal } from './ReceivePutawayModal';
import { StockLedgerPanel } from './StockLedgerPanel';

const ORDER_STATUSES: Array<'ALL' | OutboundOrderStatus> = [
  'ALL',
  'PENDING',
  'ALLOCATED',
  'PICKED',
  'DISPATCHED',
  'CANCELLED',
];

export function OperationsView() {
  const { t, i18n } = useTranslation();
  const locale = i18n.language === 'id' ? 'id-ID' : 'en-GB';
  const { pushToast } = useToast();
  const [params, updateParams] = useUrlSearchParams();

  const activeTab = params.get('tab') === 'ledger' ? 'ledger' : 'outbound';
  const page = Math.max(1, Number(params.get('page') ?? '1') || 1);
  const statusFilter = (params.get('status') ?? '') as OutboundOrderStatus | '';

  const [receiveOpen, setReceiveOpen] = useState(false);
  const [createOpen, setCreateOpen] = useState(false);
  const [inspectedOrderId, setInspectedOrderId] = useState<string | null>(null);
  const [cancelTarget, setCancelTarget] = useState<OutboundOrderSummary | null>(null);
  const [actionOrderId, setActionOrderId] = useState<string | null>(null);

  const ordersQuery = useOutboundOrders({ status: statusFilter, page, limit: 20 });
  const pickMutation = usePickOutboundOrder();
  const dispatchMutation = useDispatchOutboundOrder();
  const cancelMutation = useCancelOutboundOrder();

  const handleQuickPick = async (order: OutboundOrderSummary) => {
    setActionOrderId(order.id);
    try {
      const updated = await pickMutation.mutateAsync(order.id);
      pushToast('success', t('operations.outbound.pickSuccessToast', { orderNo: updated.order_no }));
    } catch (err) {
      pushToast('error', formatApiError(err, t));
    } finally {
      setActionOrderId(null);
    }
  };

  const handleQuickDispatch = async (order: OutboundOrderSummary) => {
    setActionOrderId(order.id);
    try {
      const updated = await dispatchMutation.mutateAsync(order.id);
      pushToast(
        'success',
        t('operations.outbound.dispatchSuccessToast', {
          orderNo: updated.order_no,
          tracking: updated.tracking_number ?? '—',
        }),
      );
    } catch (err) {
      pushToast('error', formatApiError(err, t));
    } finally {
      setActionOrderId(null);
    }
  };

  const handleConfirmCancel = async () => {
    if (!cancelTarget) return;
    setActionOrderId(cancelTarget.id);
    try {
      const updated = await cancelMutation.mutateAsync(cancelTarget.id);
      setCancelTarget(null);
      pushToast(
        'success',
        t('operations.outbound.cancelSuccessToast', { orderNo: updated.order_no }),
      );
    } catch (err) {
      setCancelTarget(null);
      pushToast('error', formatApiError(err, t));
    } finally {
      setActionOrderId(null);
    }
  };

  const columns: DataTableColumn<OutboundOrderSummary>[] = [
    {
      key: 'order_no',
      header: t('operations.outbound.colOrderNo'),
      render: (row) => (
        <div className="min-w-0">
          <div className="font-mono font-semibold text-[var(--text-primary)]">{row.order_no}</div>
          {row.tracking_number ? (
            <div className="font-mono text-[11px] text-[var(--status-normal)]">
              {row.tracking_number}
            </div>
          ) : null}
        </div>
      ),
    },
    {
      key: 'status',
      header: t('operations.outbound.colStatus'),
      render: (row) => (
        <Badge tone={orderStatusToneMap[row.status]}>
          {t(`operations.outbound.status.${row.status}`)}
        </Badge>
      ),
    },
    {
      key: 'items',
      header: t('operations.outbound.colItems'),
      align: 'right',
      render: (row) => <span className="font-mono tabular-nums">{row.item_count}</span>,
    },
    {
      key: 'progress',
      header: t('operations.outbound.colProgress'),
      align: 'right',
      render: (row) => (
        <span className="font-mono tabular-nums">
          {row.total_picked} / {row.total_allocated} / {row.total_requested}
        </span>
      ),
    },
    {
      key: 'created_at',
      header: t('operations.outbound.colCreated'),
      render: (row) => (
        <span className="font-mono text-[11px] text-[var(--text-secondary)] whitespace-nowrap tabular-nums">
          {formatDateTimeWIB(row.created_at, locale)}
        </span>
      ),
    },
    {
      key: 'actions',
      header: t('operations.outbound.colActions'),
      align: 'right',
      render: (row) => {
        const busy = actionOrderId === row.id;
        return (
          <div
            className="inline-flex items-center justify-end gap-1"
            onClick={(e) => e.stopPropagation()}
          >
            <Tooltip content={t('operations.outbound.inspectAction')}>
              <IconButton
                label={`${t('operations.outbound.inspectAction')} ${row.order_no}`}
                onClick={() => setInspectedOrderId(row.id)}
              >
                <Eye className="h-4 w-4" aria-hidden="true" />
              </IconButton>
            </Tooltip>

            {row.status === 'ALLOCATED' ? (
              <Tooltip content={t('operations.outbound.scanPackAction')}>
                <IconButton
                  label={`${t('operations.outbound.scanPackAction')} ${row.order_no}`}
                  disabled={busy}
                  onClick={() => void handleQuickPick(row)}
                >
                  <PackageCheck
                    className="h-4 w-4 text-[var(--accent-primary)]"
                    aria-hidden="true"
                  />
                </IconButton>
              </Tooltip>
            ) : null}

            {row.status === 'PICKED' ? (
              <Tooltip content={t('operations.outbound.dispatchAction')}>
                <IconButton
                  label={`${t('operations.outbound.dispatchAction')} ${row.order_no}`}
                  disabled={busy}
                  onClick={() => void handleQuickDispatch(row)}
                >
                  <Truck className="h-4 w-4 text-[var(--status-normal)]" aria-hidden="true" />
                </IconButton>
              </Tooltip>
            ) : null}

            {row.status === 'ALLOCATED' || row.status === 'PICKED' ? (
              <Tooltip content={t('operations.outbound.cancelAction')}>
                <IconButton
                  label={`${t('operations.outbound.cancelAction')} ${row.order_no}`}
                  disabled={busy}
                  onClick={() => setCancelTarget(row)}
                >
                  <Ban className="h-4 w-4 text-[var(--status-critical)]" aria-hidden="true" />
                </IconButton>
              </Tooltip>
            ) : null}
          </div>
        );
      },
    },
  ];

  return (
    <div className="space-y-5">
      <div className="flex flex-col gap-3 sm:flex-row sm:items-end sm:justify-between">
        <div>
          <h1 className="text-lg sm:text-xl font-semibold tracking-tight">
            {t('operations.title')}
          </h1>
          <p className="mt-0.5 text-xs sm:text-sm text-[var(--text-secondary)]">
            {t('operations.description')}
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <Button variant="secondary" size="sm" onClick={() => setReceiveOpen(true)}>
            <PackagePlus className="h-4 w-4" aria-hidden="true" />
            {t('operations.receive.openAction')}
          </Button>
          <Button variant="primary" size="sm" onClick={() => setCreateOpen(true)}>
            <Plus className="h-4 w-4" aria-hidden="true" />
            {t('operations.outbound.createOpenAction')}
          </Button>
        </div>
      </div>

      <div className="flex items-center gap-1 border-b border-[var(--border-subtle)]">
        <button
          type="button"
          onClick={() => updateParams({ tab: 'outbound' })}
          className={cn(
            'inline-flex items-center gap-1.5 border-b-2 px-3 py-2 text-xs font-medium transition-colors cursor-pointer',
            activeTab === 'outbound'
              ? 'border-[var(--accent-primary)] text-[var(--accent-primary)]'
              : 'border-transparent text-[var(--text-secondary)] hover:text-[var(--text-primary)]',
          )}
        >
          <ClipboardList className="h-3.5 w-3.5" aria-hidden="true" />
          {t('operations.tabs.outbound')}
        </button>
        <button
          type="button"
          onClick={() => updateParams({ tab: 'ledger' })}
          className={cn(
            'inline-flex items-center gap-1.5 border-b-2 px-3 py-2 text-xs font-medium transition-colors cursor-pointer',
            activeTab === 'ledger'
              ? 'border-[var(--accent-primary)] text-[var(--accent-primary)]'
              : 'border-transparent text-[var(--text-secondary)] hover:text-[var(--text-primary)]',
          )}
        >
          <History className="h-3.5 w-3.5" aria-hidden="true" />
          {t('operations.tabs.ledger')}
        </button>
      </div>

      {activeTab === 'outbound' ? (
        <div className="space-y-3">
          <div
            className="flex flex-wrap items-center gap-1.5"
            role="group"
            aria-label={t('operations.outbound.statusFilter')}
          >
            {ORDER_STATUSES.map((st) => {
              const active = (st === 'ALL' && !statusFilter) || st === statusFilter;
              return (
                <button
                  key={st}
                  type="button"
                  onClick={() => updateParams({ status: st === 'ALL' ? null : st, page: '1' })}
                  className={cn(
                    'rounded-md border px-2.5 py-1 text-xs font-medium transition-colors cursor-pointer',
                    active
                      ? 'border-[var(--accent-primary)] bg-[var(--accent-primary)] text-[var(--accent-primary-fg)]'
                      : 'border-[var(--border-subtle)] bg-[var(--bg-surface)] text-[var(--text-secondary)] hover:bg-[var(--bg-surface-hover)]',
                  )}
                >
                  {st === 'ALL' ? t('operations.outbound.allStatuses') : t(`operations.outbound.status.${st}`)}
                </button>
              );
            })}
          </div>

          {ordersQuery.isError ? (
            <InlineAlert tone="error" message={formatApiError(ordersQuery.error, t)} />
          ) : null}

          <DataTable
            columns={columns}
            rows={ordersQuery.data?.data ?? []}
            rowKey={(row) => row.id}
            loading={ordersQuery.isLoading}
            emptyMessage={t('operations.outbound.empty')}
            meta={ordersQuery.data?.meta}
            onPageChange={(nextPage) => updateParams({ page: String(nextPage) })}
            onRowClick={(row) => setInspectedOrderId(row.id)}
            pageLabel={(p, tp, total) => t('common.pageInfo', { page: p, totalPages: tp, total })}
            prevLabel={t('common.prev')}
            nextLabel={t('common.next')}
          />
        </div>
      ) : (
        <StockLedgerPanel />
      )}

      <ReceivePutawayModal open={receiveOpen} onClose={() => setReceiveOpen(false)} />

      <CreateOutboundModal
        open={createOpen}
        onClose={() => setCreateOpen(false)}
        onCreated={(order) => setInspectedOrderId(order.id)}
      />

      <OutboundDetailDrawer
        orderId={inspectedOrderId}
        onClose={() => setInspectedOrderId(null)}
      />

      <Dialog
        open={Boolean(cancelTarget)}
        onClose={() => setCancelTarget(null)}
        title={t('operations.outbound.cancelConfirmTitle')}
        subtitle={cancelTarget?.order_no}
        closeLabel={t('common.close')}
      >
        <div className="space-y-4">
          <p className="text-sm text-[var(--text-secondary)]">
            {t('operations.outbound.cancelConfirmBody', {
              orderNo: cancelTarget?.order_no ?? '',
            })}
          </p>
          <div className="flex items-center justify-end gap-2 pt-2 border-t border-[var(--border-subtle)]">
            <Button variant="secondary" onClick={() => setCancelTarget(null)}>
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
        </div>
      </Dialog>
    </div>
  );
}
