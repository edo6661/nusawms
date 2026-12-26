import { useEffect, useId, useState } from 'react';
import { useForm, useWatch } from 'react-hook-form';
import { zodResolver } from '@hookform/resolvers/zod';
import { useTranslation } from 'react-i18next';
import { Check, RefreshCw } from 'lucide-react';
import type { BatchDetail } from '../../../types/api';
import { ApiClientError } from '../../../lib/api-client';
import { formatApiError } from '../../../lib/error-i18n';
import { Badge } from '../../../components/ui/Badge';
import { Button } from '../../../components/ui/Button';
import { Dialog } from '../../../components/ui/Dialog';
import { InlineAlert } from '../../../components/ui/InlineAlert';
import { Input } from '../../../components/ui/Input';
import { useToast } from '../../../components/ui/useToast';
import { useOpnameMutation } from '../hooks/useOperations';
import { opnameSchema, type OpnameFormValues } from '../schemas/operationalSchemas';

interface OpnameModalProps {
  batch: BatchDetail | null;
  locationId: string | null;
  onClose: () => void;
  onRefreshLatest: () => Promise<BatchDetail | null>;
}

export function OpnameModal({
  batch,
  locationId,
  onClose,
  onRefreshLatest,
}: OpnameModalProps) {
  const { t } = useTranslation();
  const { pushToast } = useToast();
  const formId = useId();
  const opnameMutation = useOpnameMutation(locationId);

  // snapshot opened batch so 2s background polling does not clobber unsaved edits
  const [snapshotBatch, setSnapshotBatch] = useState<BatchDetail | null>(null);
  const [submitError, setSubmitError] = useState<string | null>(null);
  const [refreshedMsg, setRefreshedMsg] = useState<string | null>(null);
  const [isConflict, setIsConflict] = useState(false);
  const [refreshing, setRefreshing] = useState(false);

  const {
    control,
    register,
    handleSubmit,
    reset,
    formState: { errors },
  } = useForm<OpnameFormValues>({
    resolver: zodResolver(opnameSchema),
    defaultValues: {
      qty_on_hand: 0,
      notes: '',
    },
  });

  const watchedQty = useWatch({ control, name: 'qty_on_hand' });
  const batchId = batch?.id ?? null;

  useEffect(() => {
    if (!batchId || !batch) {
      setSnapshotBatch(null);
      return;
    }
    setSnapshotBatch((prev) => {
      if (prev && prev.id === batch.id) return prev;
      setSubmitError(null);
      setRefreshedMsg(null);
      setIsConflict(false);
      reset({
        qty_on_hand: batch.qty_on_hand,
        notes: '',
      });
      return batch;
    });
  }, [batchId, batch, reset]);

  const activeBatch = snapshotBatch ?? batch;

  const handleRefreshLatest = async () => {
    setRefreshing(true);
    setRefreshedMsg(null);
    try {
      const latest = await onRefreshLatest();
      if (latest) {
        setSnapshotBatch(latest);
        reset({
          qty_on_hand: latest.qty_on_hand,
          notes: '',
        });
        setRefreshedMsg(
          t('operations.opname.refreshedBanner', {
            version: latest.version,
            qty: latest.qty_on_hand,
          }),
        );
      }
      setSubmitError(null);
      setIsConflict(false);
    } finally {
      setRefreshing(false);
    }
  };

  const onSubmit = async (values: OpnameFormValues) => {
    if (!activeBatch) return;
    setSubmitError(null);
    setRefreshedMsg(null);
    setIsConflict(false);
    try {
      const res = await opnameMutation.mutateAsync({
        batchId: activeBatch.id,
        payload: {
          qty_on_hand: values.qty_on_hand,
          version: activeBatch.version,
          notes: values.notes?.trim() || undefined,
        },
      });
      const delta = res.qty_change > 0 ? `+${res.qty_change}` : `${res.qty_change}`;
      const batchNo = res.batch.batch_no;
      onClose();
      pushToast(
        'success',
        t('operations.opname.successToast', {
          batchNo,
          delta,
        }),
      );
    } catch (err) {
      if (err instanceof ApiClientError && err.code === 'OPTIMISTIC_LOCK_CONFLICT') {
        setIsConflict(true);
      }
      setSubmitError(formatApiError(err, t));
    }
  };

  const parsedQty = Number(watchedQty);
  const deltaNum =
    activeBatch && !Number.isNaN(parsedQty) ? parsedQty - activeBatch.qty_on_hand : 0;
  const formattedDelta = deltaNum > 0 ? `+${deltaNum}` : `${deltaNum}`;

  return (
    <Dialog
      open={Boolean(activeBatch)}
      onClose={onClose}
      title={t('operations.opname.title')}
      subtitle={
        activeBatch ? `${activeBatch.sku} · ${activeBatch.batch_no} (v${activeBatch.version})` : undefined
      }
      closeLabel={t('common.close')}
      footer={
        activeBatch ? (
          <div className="flex items-center justify-end gap-2">
            <Button variant="secondary" onClick={onClose}>
              {t('common.cancel')}
            </Button>
            <Button
              type="submit"
              form={formId}
              variant="primary"
              loading={opnameMutation.isPending}
            >
              <Check className="h-4 w-4 shrink-0" aria-hidden="true" />
              {t('operations.opname.submit')}
            </Button>
          </div>
        ) : undefined
      }
    >
      {activeBatch ? (
        <form id={formId} noValidate onSubmit={handleSubmit(onSubmit)} className="space-y-4">
          <div className="grid grid-cols-3 gap-2 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface-elevated)] p-3 text-xs">
            <div>
              <div className="text-[var(--text-muted)]">{t('inspector.onHand')}</div>
              <div className="font-mono font-semibold tabular-nums">
                {activeBatch.qty_on_hand} {t('common.pcs')}
              </div>
            </div>
            <div>
              <div className="text-[var(--text-muted)]">{t('inspector.reserved')}</div>
              <div className="font-mono font-semibold tabular-nums">
                {activeBatch.qty_reserved} {t('common.pcs')}
              </div>
            </div>
            <div>
              <div className="text-[var(--text-muted)]">{t('operations.opname.lockVersion')}</div>
              <div className="font-mono font-semibold tabular-nums">v{activeBatch.version}</div>
            </div>
          </div>

          {refreshedMsg ? <InlineAlert tone="success" message={refreshedMsg} /> : null}

          {submitError ? (
            <div className="space-y-2">
              <InlineAlert tone="error" message={submitError} />
              {isConflict ? (
                <Button
                  size="sm"
                  variant="secondary"
                  loading={refreshing}
                  onClick={() => void handleRefreshLatest()}
                >
                  <RefreshCw className="h-3.5 w-3.5" aria-hidden="true" />
                  {t('operations.opname.refreshLatest')}
                </Button>
              ) : null}
            </div>
          ) : null}

          <div className="space-y-1.5">
            <Input
              type="number"
              min={activeBatch.qty_reserved}
              step={1}
              data-autofocus="true"
              label={t('operations.opname.newQtyLabel')}
              hint={t('operations.opname.newQtyHint', { reserved: activeBatch.qty_reserved })}
              className="font-mono tabular-nums"
              error={errors.qty_on_hand?.message ? t(errors.qty_on_hand.message) : undefined}
              {...register('qty_on_hand')}
            />
            {deltaNum !== 0 ? (
              <Badge
                tone={deltaNum > 0 ? 'normal' : 'warning'}
                className="font-mono tabular-nums"
              >
                {t('operations.opname.deltaPreview', { delta: formattedDelta })}
              </Badge>
            ) : null}
          </div>

          <Input
            label={t('operations.opname.notesLabel')}
            placeholder={t('operations.opname.notesPlaceholder')}
            error={errors.notes?.message ? t(errors.notes.message) : undefined}
            {...register('notes')}
          />
        </form>
      ) : null}
    </Dialog>
  );
}
