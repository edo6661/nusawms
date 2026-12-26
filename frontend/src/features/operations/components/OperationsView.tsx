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
  RefreshCw,
  RotateCcw,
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
import { useToast } from '../../../components/ui/useToast';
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
  'ALLOCATED',
  'PICKED',
  'DISPATCHED',
  'CANCELLED',
  'PENDING',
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
  const [cancelError, setCancelError] = useState<string | null>(null);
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

  const handleOpenCancel = (order: OutboundOrderSummary) => {
    setCancelError(null);
    setCancelTarget(order);
  };

  const handleCloseCancel = () => {
    setCancelError(null);
    setCancelTarget(null);
  };

  const handleConfirmCancel = async () => {
    if (!cancelTarget) return;
    setCancelError(null);
    setActionOrderId(cancelTarget.id);
    try {
      const updated = await cancelMutation.mutateAsync(cancelTarget.id);
      setCancelTarget(null);
      pushToast(
        'success',
        t('operations.outbound.cancelSuccessToast', { orderNo: updated.order_no }),
      );
    } catch (err) {
      setCancelError(formatApiError(err, t));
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
          <button
            type="button"
            onClick={() => setInspectedOrderId(row.id)}
            className="whitespace-nowrap font-mono font-semibold text-[var(--accent-primary)] hover:underline text-left cursor-pointer focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--accent-primary)] rounded-sm"
          >
            {row.order_no}
          </button>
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
        <span className="font-mono text-[11px] tabular-nums text-[var(--text-secondary)] whitespace-nowrap">
          {t('operations.outbound.progressBrief', {
            picked: row.total_picked,
            allocated: row.total_allocated,
            requested: row.total_requested,
          })}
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
        const canCancel = row.status === 'ALLOCATED' || row.status === 'PICKED';
        return (
          <div className="inline-flex items-center justify-end gap-1.5">
            <Tooltip content={t('operations.outbound.inspectAction')}>
              <IconButton
                showNativeTitle={false}
                label={`${t('operations.outbound.inspectAction')} ${row.order_no}`}
                onClick={() => setInspectedOrderId(row.id)}
              >
                <Eye className="h-4 w-4" aria-hidden="true" />
              </IconButton>
            </Tooltip>

            {row.status === 'ALLOCATED' ? (
              <Tooltip content={t('operations.outbound.scanPackAction')}>
                <IconButton
                  showNativeTitle={false}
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
                  showNativeTitle={false}
                  label={`${t('operations.outbound.dispatchAction')} ${row.order_no}`}
                  disabled={busy}
                  onClick={() => void handleQuickDispatch(row)}
                >
                  <Truck className="h-4 w-4 text-[var(--status-normal)]" aria-hidden="true" />
                </IconButton>
              </Tooltip>
            ) : null}

            {canCancel ? (
              <>
                <span className="mx-0.5 h-4 w-px bg-[var(--border-subtle)]" aria-hidden="true" />
                <Tooltip content={t('operations.outbound.cancelAction')}>
                  <IconButton
                    showNativeTitle={false}
                    label={`${t('operations.outbound.cancelAction')} ${row.order_no}`}
                    disabled={busy}
                    onClick={() => handleOpenCancel(row)}
                  >
                    <Ban className="h-4 w-4 text-[var(--status-critical)]" aria-hidden="true" />
                  </IconButton>
                </Tooltip>
              </>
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
            <PackagePlus className="h-4 w-4 shrink-0" aria-hidden="true" />
            {t('operations.receive.openAction')}
          </Button>
          <Button variant="primary" size="sm" onClick={() => setCreateOpen(true)}>
            <Plus className="h-4 w-4 shrink-0" aria-hidden="true" />
            {t('operations.outbound.createOpenAction')}
          </Button>
        </div>
      </div>

      <div
        role="tablist"
        aria-label={t('operations.title')}
        className="flex items-center gap-1 border-b border-[var(--border-subtle)]"
      >
        <button
          type="button"
          role="tab"
          id="ops-tab-outbound"
          aria-selected={activeTab === 'outbound'}
          aria-controls="ops-panel-outbound"
          onClick={() => updateParams({ tab: 'outbound' })}
          className={cn(
            'inline-flex min-h-10 sm:min-h-9 items-center gap-1.5 border-b-2 px-3 py-2 text-xs font-medium transition-colors cursor-pointer focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--accent-primary)]',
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
          role="tab"
          id="ops-tab-ledger"
          aria-selected={activeTab === 'ledger'}
          aria-controls="ops-panel-ledger"
          onClick={() => updateParams({ tab: 'ledger' })}
          className={cn(
            'inline-flex min-h-10 sm:min-h-9 items-center gap-1.5 border-b-2 px-3 py-2 text-xs font-medium transition-colors cursor-pointer focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--accent-primary)]',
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
        <div
          id="ops-panel-outbound"
          role="tabpanel"
          aria-labelledby="ops-tab-outbound"
          className="space-y-3"
        >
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
                  aria-pressed={active}
                  onClick={() => updateParams({ status: st === 'ALL' ? null : st, page: '1' })}
                  className={cn(
                    'min-h-10 sm:min-h-8 rounded-md border px-2.5 py-1 text-xs font-medium transition-colors cursor-pointer focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--accent-primary)]',
                    active
                      ? 'border-[var(--accent-primary)] bg-[var(--accent-primary)] text-[var(--accent-primary-fg)]'
                      : 'border-[var(--border-subtle)] bg-[var(--bg-surface)] text-[var(--text-secondary)] hover:bg-[var(--bg-surface-hover)]',
                  )}
                >
                  {st === 'ALL'
                    ? t('operations.outbound.allStatuses')
                    : t(`operations.outbound.status.${st}`)}
                </button>
              );
            })}
            {statusFilter ? (
              <Button
                size="sm"
                variant="ghost"
                onClick={() => updateParams({ status: null, page: '1' })}
              >
                <RotateCcw className="h-3.5 w-3.5" aria-hidden="true" />
                {t('common.clearFilters')}
              </Button>
            ) : null}
          </div>

          {ordersQuery.isError ? (
            <div className="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-[var(--status-critical)]/30 bg-[var(--status-critical-bg)] px-3.5 py-2.5">
              <InlineAlert
                tone="error"
                message={formatApiError(ordersQuery.error, t)}
                className="border-0 bg-transparent p-0"
              />
              <Button size="sm" variant="secondary" onClick={() => void ordersQuery.refetch()}>
                <RefreshCw className="h-3.5 w-3.5" aria-hidden="true" />
                {t('common.retry')}
              </Button>
            </div>
          ) : null}

          <DataTable
            columns={columns}
            rows={ordersQuery.data?.data ?? []}
            rowKey={(row) => row.id}
            loading={ordersQuery.isLoading}
            emptyMessage={t('operations.outbound.empty')}
            emptyAction={
              statusFilter ? (
                <Button
                  size="sm"
                  variant="secondary"
                  onClick={() => updateParams({ status: null, page: '1' })}
                >
                  <RotateCcw className="h-3.5 w-3.5" aria-hidden="true" />
                  {t('common.clearFilters')}
                </Button>
              ) : undefined
            }
            meta={ordersQuery.data?.meta}
            onPageChange={(nextPage) => updateParams({ page: String(nextPage) })}
            pageLabel={(p, tp, total) => t('common.pageInfo', { page: p, totalPages: tp, total })}
            prevLabel={t('common.prev')}
            nextLabel={t('common.next')}
          />
        </div>
      ) : (
        <div id="ops-panel-ledger" role="tabpanel" aria-labelledby="ops-tab-ledger">
          <StockLedgerPanel />
        </div>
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
        onClose={handleCloseCancel}
        title={t('operations.outbound.cancelConfirmTitle')}
        subtitle={cancelTarget?.order_no}
        closeLabel={t('common.close')}
        footer={
          <div className="flex items-center justify-end gap-2">
            <Button variant="secondary" onClick={handleCloseCancel}>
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
          {cancelTarget ? (
            <div className="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface-elevated)] px-3 py-2 text-xs">
              <Badge tone={orderStatusToneMap[cancelTarget.status]}>
                {t(`operations.outbound.status.${cancelTarget.status}`)}
              </Badge>
              <span className="font-mono tabular-nums text-[var(--text-secondary)]">
                {t('operations.outbound.cancelSummary', {
                  allocated: cancelTarget.total_allocated,
                  lines: cancelTarget.item_count,
                })}
              </span>
            </div>
          ) : null}
          <p className="text-sm text-[var(--text-secondary)]">
            {t('operations.outbound.cancelConfirmBody', {
              orderNo: cancelTarget?.order_no ?? '',
            })}
          </p>
        </div>
      </Dialog>
    </div>
  );
}
