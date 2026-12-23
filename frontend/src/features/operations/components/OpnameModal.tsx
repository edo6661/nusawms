import { useEffect, useState } from 'react';
import { useForm } from 'react-hook-form';
import { zodResolver } from '@hookform/resolvers/zod';
import { useTranslation } from 'react-i18next';
import { Check, RefreshCw } from 'lucide-react';
import type { BatchDetail } from '../../../types/api';
import { ApiClientError } from '../../../lib/api-client';
import { formatApiError } from '../../../lib/error-i18n';
import { Button } from '../../../components/ui/Button';
import { Dialog } from '../../../components/ui/Dialog';
import { InlineAlert } from '../../../components/ui/InlineAlert';
import { Input } from '../../../components/ui/Input';
import { useToast } from '../../../components/ui/Toast';
import { useOpnameMutation } from '../hooks/useOperations';
import { opnameSchema, type OpnameFormValues } from '../schemas/operationalSchemas';

interface OpnameModalProps {
  batch: BatchDetail | null;
  locationId: string | null;
  onClose: () => void;
  onRefreshLatest: () => Promise<void>;
}

export function OpnameModal({
  batch,
  locationId,
  onClose,
  onRefreshLatest,
}: OpnameModalProps) {
  const { t } = useTranslation();
  const { pushToast } = useToast();
  const opnameMutation = useOpnameMutation(locationId);
  const [submitError, setSubmitError] = useState<string | null>(null);
  const [isConflict, setIsConflict] = useState(false);
  const [refreshing, setRefreshing] = useState(false);

  const {
    register,
    handleSubmit,
    reset,
    formState: { errors },
  } = useForm<OpnameFormValues>({
    resolver: zodResolver(opnameSchema),
    defaultValues: {
      qty_on_hand: batch?.qty_on_hand ?? 0,
      notes: '',
    },
  });

  useEffect(() => {
    if (batch) {
      setSubmitError(null);
      setIsConflict(false);
      reset({
        qty_on_hand: batch.qty_on_hand,
        notes: '',
      });
    }
  }, [batch?.id, batch?.version, batch?.qty_on_hand, reset, batch]);

  const handleRefreshLatest = async () => {
    setRefreshing(true);
    try {
      await onRefreshLatest();
      setSubmitError(null);
      setIsConflict(false);
    } finally {
      setRefreshing(false);
    }
  };

  const onSubmit = async (values: OpnameFormValues) => {
    if (!batch) return;
    setSubmitError(null);
    setIsConflict(false);
    try {
      const res = await opnameMutation.mutateAsync({
        batchId: batch.id,
        payload: {
          qty_on_hand: values.qty_on_hand,
          version: batch.version,
          notes: values.notes?.trim() || undefined,
        },
      });
      const delta = res.qty_change > 0 ? `+${res.qty_change}` : `${res.qty_change}`;
      pushToast(
        'success',
        t('operations.opname.successToast', {
          batchNo: res.batch.batch_no,
          delta,
        }),
      );
      onClose();
    } catch (err) {
      if (err instanceof ApiClientError && err.code === 'OPTIMISTIC_LOCK_CONFLICT') {
        setIsConflict(true);
      }
      setSubmitError(formatApiError(err, t));
    }
  };

  return (
    <Dialog
      open={Boolean(batch)}
      onClose={onClose}
      title={t('operations.opname.title')}
      subtitle={batch ? `${batch.sku} · ${batch.batch_no} (v${batch.version})` : undefined}
      closeLabel={t('common.close')}
    >
      {batch ? (
        <form onSubmit={handleSubmit(onSubmit)} className="space-y-4">
          <div className="grid grid-cols-3 gap-2 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface-elevated)] p-3 text-xs">
            <div>
              <div className="text-[var(--text-muted)]">{t('inspector.onHand')}</div>
              <div className="font-mono font-semibold tabular-nums">
                {batch.qty_on_hand} {t('common.pcs')}
              </div>
            </div>
            <div>
              <div className="text-[var(--text-muted)]">{t('inspector.reserved')}</div>
              <div className="font-mono font-semibold tabular-nums">
                {batch.qty_reserved} {t('common.pcs')}
              </div>
            </div>
            <div>
              <div className="text-[var(--text-muted)]">{t('operations.opname.lockVersion')}</div>
              <div className="font-mono font-semibold tabular-nums">v{batch.version}</div>
            </div>
          </div>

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

          <Input
            type="number"
            min={0}
            step={1}
            autoFocus
            label={t('operations.opname.newQtyLabel')}
            hint={t('operations.opname.newQtyHint', { reserved: batch.qty_reserved })}
            className="font-mono tabular-nums"
            error={errors.qty_on_hand?.message ? t(errors.qty_on_hand.message) : undefined}
            {...register('qty_on_hand')}
          />

          <Input
            label={t('operations.opname.notesLabel')}
            placeholder={t('operations.opname.notesPlaceholder')}
            error={errors.notes?.message ? t(errors.notes.message) : undefined}
            {...register('notes')}
          />

          <div className="flex items-center justify-end gap-2 pt-2 border-t border-[var(--border-subtle)]">
            <Button variant="secondary" onClick={onClose}>
              {t('common.cancel')}
            </Button>
            <Button type="submit" variant="primary" loading={opnameMutation.isPending}>
              <Check className="h-4 w-4" aria-hidden="true" />
              {t('operations.opname.submit')}
            </Button>
          </div>
        </form>
      ) : null}
    </Dialog>
  );
}
