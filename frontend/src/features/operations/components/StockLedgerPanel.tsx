import { useTranslation } from 'react-i18next';
import { ArrowRight, RefreshCw, RotateCcw } from 'lucide-react';
import type { MovementType, StockLedgerEntry } from '../../../types/api';
import { formatDateTimeWIB } from '../../../lib/date-wib';
import { formatApiError } from '../../../lib/error-i18n';
import { useUrlSearchParams } from '../../../lib/use-url-params';
import { Badge } from '../../../components/ui/Badge';
import { Button } from '../../../components/ui/Button';
import { DataTable, type DataTableColumn } from '../../../components/ui/DataTable';
import { InlineAlert } from '../../../components/ui/InlineAlert';
import { Select } from '../../../components/ui/Select';
import { useLocations } from '../../rack-map/hooks/useRackMap';
import { useLedgerList, useProducts } from '../hooks/useOperations';

const MOVEMENT_TYPES: MovementType[] = [
  'RECEIVE_PUTAWAY',
  'RESERVE',
  'RELEASE',
  'DISPATCH',
  'OPNAME_ADJ',
  'STATUS_CHANGE',
];

export function StockLedgerPanel() {
  const { t, i18n } = useTranslation();
  const locale = i18n.language === 'id' ? 'id-ID' : 'en-GB';
  const [params, updateParams] = useUrlSearchParams();

  const page = Math.max(1, Number(params.get('ledgerPage') ?? '1') || 1);
  const movementType = (params.get('movement_type') ?? '') as MovementType | '';
  const productId = params.get('product_id') ?? '';
  const locationId = params.get('location_id') ?? '';
  const hasFilters = Boolean(movementType || productId || locationId);

  const productsQuery = useProducts();
  const locationsQuery = useLocations();
  const ledgerQuery = useLedgerList({
    productId: productId || undefined,
    locationId: locationId || undefined,
    movementType: movementType || undefined,
    page,
    limit: 20,
  });

  const clearFilters = () => {
    updateParams({
      movement_type: null,
      product_id: null,
      location_id: null,
      ledgerPage: '1',
    });
  };

  const columns: DataTableColumn<StockLedgerEntry>[] = [
    {
      key: 'created_at',
      header: t('operations.ledger.colTime'),
      render: (row) => (
        <span className="font-mono text-[11px] text-[var(--text-secondary)] whitespace-nowrap tabular-nums">
          {formatDateTimeWIB(row.created_at, locale)}
        </span>
      ),
    },
    {
      key: 'movement_type',
      header: t('operations.ledger.colType'),
      render: (row) => (
        <Badge tone="neutral">{t(`inspector.movementType.${row.movement_type}`)}</Badge>
      ),
    },
    {
      key: 'sku',
      header: t('operations.ledger.colSkuBatch'),
      render: (row) => (
        <div className="min-w-0">
          <div className="font-mono font-semibold text-[var(--text-primary)]">{row.sku}</div>
          <div className="font-mono text-[11px] text-[var(--text-secondary)]">{row.batch_no}</div>
        </div>
      ),
    },
    {
      key: 'location',
      header: t('operations.ledger.colLocation'),
      render: (row) => <span className="font-mono font-medium">{row.location_code}</span>,
    },
    {
      key: 'qty_change',
      header: t('operations.ledger.colDelta'),
      align: 'right',
      render: (row) => (
        <span
          className={
            row.qty_change > 0
              ? 'font-mono font-semibold tabular-nums text-[var(--status-normal)]'
              : row.qty_change < 0
                ? 'font-mono font-semibold tabular-nums text-[var(--status-critical)]'
                : 'font-mono font-semibold tabular-nums text-[var(--text-secondary)]'
          }
        >
          {row.qty_change > 0 ? `+${row.qty_change}` : row.qty_change}
        </span>
      ),
    },
    {
      key: 'snapshot',
      header: t('operations.ledger.colSnapshot'),
      align: 'right',
      render: (row) => (
        <span className="inline-flex items-center justify-end gap-1 font-mono tabular-nums text-[var(--text-secondary)]">
          {row.qty_before}
          <ArrowRight className="h-3 w-3" aria-hidden="true" />
          {row.qty_after}
        </span>
      ),
    },
    {
      key: 'reference',
      header: t('operations.ledger.colReference'),
      render: (row) => (
        <div className="max-w-[200px]">
          <div className="font-mono text-[11px] truncate">{row.reference_id || '—'}</div>
          {row.notes ? (
            <div className="text-[11px] text-[var(--text-muted)] truncate">{row.notes}</div>
          ) : null}
        </div>
      ),
    },
  ];

  return (
    <div className="space-y-3">
      <div className="flex flex-col sm:flex-row sm:items-center gap-2.5">
        <div className="grid grid-cols-1 sm:grid-cols-3 gap-2.5 flex-1">
          <Select
            aria-label={t('operations.ledger.filterMovement')}
            value={movementType}
            onChange={(e) =>
              updateParams({ movement_type: e.target.value || null, ledgerPage: '1' })
            }
          >
            <option value="">{t('operations.ledger.allMovements')}</option>
            {MOVEMENT_TYPES.map((mt) => (
              <option key={mt} value={mt}>
                {t(`inspector.movementType.${mt}`)}
              </option>
            ))}
          </Select>

          <Select
            aria-label={t('operations.ledger.filterProduct')}
            value={productId}
            onChange={(e) =>
              updateParams({ product_id: e.target.value || null, ledgerPage: '1' })
            }
          >
            <option value="">{t('operations.ledger.allProducts')}</option>
            {(productsQuery.data ?? []).map((p) => (
              <option key={p.id} value={p.id}>
                {p.sku} — {p.name}
              </option>
            ))}
          </Select>

          <Select
            aria-label={t('operations.ledger.filterLocation')}
            value={locationId}
            onChange={(e) =>
              updateParams({ location_id: e.target.value || null, ledgerPage: '1' })
            }
          >
            <option value="">{t('operations.ledger.allLocations')}</option>
            {(locationsQuery.data ?? []).map((loc) => (
              <option key={loc.id} value={loc.id}>
                {loc.code}
              </option>
            ))}
          </Select>
        </div>

        {hasFilters ? (
          <Button size="sm" variant="ghost" onClick={clearFilters} className="self-start sm:self-auto shrink-0">
            <RotateCcw className="h-3.5 w-3.5" aria-hidden="true" />
            {t('common.clearFilters')}
          </Button>
        ) : null}
      </div>

      {ledgerQuery.isError ? (
        <div className="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-[var(--status-critical)]/30 bg-[var(--status-critical-bg)] px-3.5 py-2.5">
          <InlineAlert
            tone="error"
            message={formatApiError(ledgerQuery.error, t)}
            className="border-0 bg-transparent p-0"
          />
          <Button size="sm" variant="secondary" onClick={() => void ledgerQuery.refetch()}>
            <RefreshCw className="h-3.5 w-3.5" aria-hidden="true" />
            {t('common.retry')}
          </Button>
        </div>
      ) : null}

      <DataTable
        columns={columns}
        rows={ledgerQuery.data?.data ?? []}
        rowKey={(row) => row.id}
        loading={ledgerQuery.isLoading}
        emptyMessage={t('operations.ledger.empty')}
        emptyAction={
          hasFilters ? (
            <Button size="sm" variant="secondary" onClick={clearFilters}>
              <RotateCcw className="h-3.5 w-3.5" aria-hidden="true" />
              {t('common.clearFilters')}
            </Button>
          ) : undefined
        }
        meta={ledgerQuery.data?.meta}
        onPageChange={(nextPage) => updateParams({ ledgerPage: String(nextPage) })}
        pageLabel={(p, tp, total) => t('common.pageInfo', { page: p, totalPages: tp, total })}
        prevLabel={t('common.prev')}
        nextLabel={t('common.next')}
      />
    </div>
  );
}
