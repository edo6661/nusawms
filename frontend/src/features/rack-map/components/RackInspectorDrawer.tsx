import { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { ArrowRight, ClipboardCheck, History, Lock, Package, PackagePlus, Unlock } from 'lucide-react';
import type {
  BatchDetail,
  CapacityAlertLevel,
  ExpiryAlertLevel,
  LocationRackSummary,
} from '../../../types/api';
import { cn } from '../../../lib/cn';
import { formatDateTimeWIB, formatDateWIB } from '../../../lib/date-wib';
import { formatApiError } from '../../../lib/error-i18n';
import { Badge, type BadgeTone } from '../../../components/ui/Badge';
import { Button } from '../../../components/ui/Button';
import { Dialog } from '../../../components/ui/Dialog';
import { InlineAlert } from '../../../components/ui/InlineAlert';
import { Skeleton } from '../../../components/ui/Skeleton';
import { OpnameModal } from '../../operations/components/OpnameModal';
import { ReceivePutawayModal } from '../../operations/components/ReceivePutawayModal';
import {
  useLocationBatches,
  useLocationLedger,
  useToggleBatchStatus,
} from '../hooks/useRackMap';

interface RackInspectorDrawerProps {
  location: LocationRackSummary | null;
  onClose: () => void;
}

const expiryToneMap: Record<ExpiryAlertLevel, BadgeTone> = {
  NON_PERISHABLE: 'neutral',
  OK: 'normal',
  WARNING: 'warning',
  CRITICAL: 'critical',
  EXPIRED: 'critical',
};

const capacityBarTone: Record<CapacityAlertLevel, string> = {
  NORMAL: 'bg-[var(--status-normal)]',
  WARNING: 'bg-[var(--status-warning)]',
  CRITICAL: 'bg-[var(--status-critical)]',
};

export function RackInspectorDrawer({ location, onClose }: RackInspectorDrawerProps) {
  const { t, i18n } = useTranslation();
  const locale = i18n.language === 'id' ? 'id-ID' : 'en-GB';
  const locationId = location?.id ?? null;

  const batchesQuery = useLocationBatches(locationId);
  const ledgerQuery = useLocationLedger(locationId);
  const toggleMutation = useToggleBatchStatus(locationId);

  const [feedback, setFeedback] = useState<{ tone: 'error' | 'success'; message: string } | null>(
    null,
  );
  const [pendingBatchId, setPendingBatchId] = useState<string | null>(null);
  const [opnameBatchId, setOpnameBatchId] = useState<string | null>(null);
  const [receiveOpen, setReceiveOpen] = useState(false);

  useEffect(() => {
    setFeedback(null);
    setPendingBatchId(null);
    setOpnameBatchId(null);
    setReceiveOpen(false);
  }, [locationId]);

  const activeLocation = batchesQuery.data?.location ?? location;
  const batches = batchesQuery.data?.batches ?? [];
  const ledger = ledgerQuery.data ?? [];
  const opnameBatch = batches.find((b) => b.id === opnameBatchId) ?? null;

  const handleToggleStatus = async (batch: BatchDetail) => {
    const targetStatus = batch.status === 'AVAILABLE' ? 'HOLD' : 'AVAILABLE';
    setFeedback(null);
    setPendingBatchId(batch.id);
    try {
      await toggleMutation.mutateAsync({ batchId: batch.id, targetStatus });
      setFeedback({
        tone: 'success',
        message: t('inspector.holdSuccess', {
          batchNo: batch.batch_no,
          status: t(`inspector.batchStatus.${targetStatus}`),
        }),
      });
    } catch (err) {
      setFeedback({
        tone: 'error',
        message: formatApiError(err, t),
      });
    } finally {
      setPendingBatchId(null);
    }
  };

  return (
    <>
      <Dialog
        open={Boolean(location)}
        onClose={onClose}
        variant="drawer"
        title={activeLocation ? t('inspector.title', { code: activeLocation.code }) : ''}
        subtitle={
          activeLocation
            ? t('inspector.subtitle', {
                zone: activeLocation.zone,
                aisle: activeLocation.aisle,
                rack: activeLocation.rack,
                bin: activeLocation.bin,
              })
            : undefined
        }
        closeLabel={t('common.close')}
      >
        {activeLocation ? (
          <div className="space-y-5">
            <div className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface-elevated)] p-3.5">
              <div className="flex items-center justify-between text-xs">
                <span className="font-medium text-[var(--text-secondary)]">
                  {t('inspector.capacityLabel')}
                </span>
                <span className="font-mono font-semibold tabular-nums">
                  {activeLocation.current_occupancy} / {activeLocation.max_capacity} {t('common.pcs')} (
                  {activeLocation.occupancy_pct.toFixed(1)}%)
                </span>
              </div>
              <div className="mt-2 h-2 w-full overflow-hidden rounded-full bg-[var(--bg-canvas)] border border-[var(--border-subtle)]">
                <div
                  className={cn(
                    'h-full rounded-full transition-all',
                    capacityBarTone[activeLocation.capacity_alert],
                  )}
                  style={{ width: `${Math.min(100, Math.max(0, activeLocation.occupancy_pct))}%` }}
                />
              </div>
              <div className="mt-2 flex flex-wrap items-center justify-between gap-2">
                <p className="text-[11px] text-[var(--text-muted)] tabular-nums">
                  {t('inspector.availableCapacity', { count: activeLocation.available_capacity })}
                </p>
                {activeLocation.location_type === 'STORAGE' ? (
                  <Button size="sm" variant="secondary" onClick={() => setReceiveOpen(true)}>
                    <PackagePlus className="h-3.5 w-3.5" aria-hidden="true" />
                    {t('operations.receive.openAction')}
                  </Button>
                ) : null}
              </div>
            </div>

            {feedback ? <InlineAlert tone={feedback.tone} message={feedback.message} /> : null}

            <section aria-label={t('inspector.batchesTitle')}>
              <div className="flex items-center gap-2 mb-2.5">
                <Package className="h-4 w-4 text-[var(--text-secondary)]" aria-hidden="true" />
                <h3 className="text-xs font-semibold uppercase tracking-wider text-[var(--text-secondary)]">
                  {t('inspector.batchesTitle')}
                </h3>
              </div>

              {batchesQuery.isLoading ? (
                <div className="space-y-2.5">
                  <Skeleton className="h-24 w-full" />
                  <Skeleton className="h-24 w-full" />
                </div>
              ) : batchesQuery.isError ? (
                <InlineAlert tone="error" message={formatApiError(batchesQuery.error, t)} />
              ) : batches.length === 0 ? (
                <div className="rounded-lg border border-dashed border-[var(--border-subtle)] p-4 text-center text-xs text-[var(--text-muted)]">
                  {t('inspector.noBatches')}
                </div>
              ) : (
                <div className="space-y-2.5">
                  {batches.map((batch) => {
                    const isHold = batch.status === 'HOLD';
                    const isMutating = pendingBatchId === batch.id;
                    return (
                      <div
                        key={batch.id}
                        className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] p-3 space-y-2.5"
                      >
                        <div className="flex items-start justify-between gap-2">
                          <div className="min-w-0">
                            <div className="flex flex-wrap items-center gap-1.5">
                              <span className="font-mono text-xs font-semibold text-[var(--text-primary)]">
                                {batch.sku}
                              </span>
                              <Badge tone={isHold ? 'hold' : 'normal'}>
                                {t(`inspector.batchStatus.${batch.status}`)}
                              </Badge>
                              <Badge tone={expiryToneMap[batch.expiry_alert]}>
                                {t(`inspector.expiryStatus.${batch.expiry_alert}`)}
                              </Badge>
                            </div>
                            <p className="mt-0.5 text-xs text-[var(--text-secondary)] truncate">
                              {batch.product_name}
                            </p>
                          </div>
                          <span className="font-mono text-[11px] text-[var(--text-muted)] shrink-0">
                            {t('inspector.version', { version: batch.version })}
                          </span>
                        </div>

                        <div className="grid grid-cols-2 sm:grid-cols-4 gap-2 rounded-md bg-[var(--bg-surface-elevated)] px-2.5 py-2 text-[11px]">
                          <div>
                            <div className="text-[var(--text-muted)]">{t('inspector.batchNo')}</div>
                            <div className="font-mono font-medium truncate">{batch.batch_no}</div>
                          </div>
                          <div>
                            <div className="text-[var(--text-muted)]">{t('inspector.expiry')}</div>
                            <div className="font-mono font-medium tabular-nums">
                              {batch.expiry_date
                                ? formatDateWIB(batch.expiry_date, locale)
                                : t('inspector.nonPerishable')}
                            </div>
                          </div>
                          <div>
                            <div className="text-[var(--text-muted)]">{t('inspector.onHand')}</div>
                            <div className="font-mono font-semibold tabular-nums">
                              {batch.qty_on_hand} {t('common.pcs')}
                            </div>
                          </div>
                          <div>
                            <div className="text-[var(--text-muted)]">
                              {t('inspector.available')} / {t('inspector.reserved')}
                            </div>
                            <div className="font-mono font-semibold tabular-nums">
                              {batch.qty_available} / {batch.qty_reserved}
                            </div>
                          </div>
                        </div>

                        <div className="flex flex-wrap justify-end gap-2">
                          <Button
                            size="sm"
                            variant="secondary"
                            onClick={() => setOpnameBatchId(batch.id)}
                          >
                            <ClipboardCheck className="h-3.5 w-3.5" aria-hidden="true" />
                            {t('inspector.opnameAction')}
                          </Button>
                          <Button
                            size="sm"
                            variant={isHold ? 'secondary' : 'danger'}
                            loading={isMutating}
                            onClick={() => void handleToggleStatus(batch)}
                          >
                            {isHold ? (
                              <Unlock className="h-3.5 w-3.5" aria-hidden="true" />
                            ) : (
                              <Lock className="h-3.5 w-3.5" aria-hidden="true" />
                            )}
                            {isHold ? t('inspector.releaseHoldAction') : t('inspector.holdAction')}
                          </Button>
                        </div>
                      </div>
                    );
                  })}
                </div>
              )}
            </section>

            <section aria-label={t('inspector.ledgerTitle')}>
              <div className="flex items-center gap-2 mb-2.5">
                <History className="h-4 w-4 text-[var(--text-secondary)]" aria-hidden="true" />
                <h3 className="text-xs font-semibold uppercase tracking-wider text-[var(--text-secondary)]">
                  {t('inspector.ledgerTitle')}
                </h3>
              </div>

              {ledgerQuery.isLoading ? (
                <Skeleton className="h-28 w-full" />
              ) : ledgerQuery.isError ? (
                <InlineAlert tone="error" message={formatApiError(ledgerQuery.error, t)} />
              ) : ledger.length === 0 ? (
                <div className="rounded-lg border border-dashed border-[var(--border-subtle)] p-4 text-center text-xs text-[var(--text-muted)]">
                  {t('inspector.noLedger')}
                </div>
              ) : (
                <div className="divide-y divide-[var(--border-subtle)] rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)]">
                  {ledger.map((entry) => (
                    <div key={entry.id} className="px-3 py-2.5 text-xs">
                      <div className="flex items-center justify-between gap-2">
                        <span className="font-medium text-[var(--text-primary)]">
                          {t(`inspector.movementType.${entry.movement_type}`)}
                        </span>
                        <span className="font-mono font-semibold tabular-nums">
                          {entry.qty_change > 0 ? `+${entry.qty_change}` : entry.qty_change}
                        </span>
                      </div>
                      <div className="mt-0.5 flex flex-wrap items-center justify-between gap-1 text-[11px] text-[var(--text-secondary)]">
                        <span className="font-mono">
                          {entry.sku} · {entry.batch_no}
                        </span>
                        <span className="inline-flex items-center gap-1 font-mono tabular-nums">
                          {entry.qty_before}
                          <ArrowRight className="h-3 w-3" aria-hidden="true" />
                          {entry.qty_after}
                        </span>
                      </div>
                      <div className="mt-0.5 text-[10px] text-[var(--text-muted)] tabular-nums">
                        {formatDateTimeWIB(entry.created_at, locale)}
                        {entry.notes ? ` · ${entry.notes}` : ''}
                      </div>
                    </div>
                  ))}
                </div>
              )}
            </section>
          </div>
        ) : null}
      </Dialog>

      <OpnameModal
        batch={opnameBatch}
        locationId={locationId}
        onClose={() => setOpnameBatchId(null)}
        onRefreshLatest={async () => {
          const [refreshed] = await Promise.all([batchesQuery.refetch(), ledgerQuery.refetch()]);
          return refreshed.data?.batches.find((b) => b.id === opnameBatchId) ?? null;
        }}
      />

      <ReceivePutawayModal
        open={receiveOpen}
        onClose={() => setReceiveOpen(false)}
        defaultLocationId={activeLocation?.id}
      />
    </>
  );
}
