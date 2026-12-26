import { useEffect, useId, useMemo, useState } from 'react';
import { useForm, useWatch } from 'react-hook-form';
import { zodResolver } from '@hookform/resolvers/zod';
import { useTranslation } from 'react-i18next';
import { AlertTriangle, PackagePlus } from 'lucide-react';
import { formatApiError } from '../../../lib/error-i18n';
import { Button } from '../../../components/ui/Button';
import { Dialog } from '../../../components/ui/Dialog';
import { InlineAlert } from '../../../components/ui/InlineAlert';
import { Input } from '../../../components/ui/Input';
import { Select } from '../../../components/ui/Select';
import { useToast } from '../../../components/ui/useToast';
import { useLocations } from '../../rack-map/hooks/useRackMap';
import { useProducts, useReceivePutaway } from '../hooks/useOperations';
import {
  receivePutawaySchema,
  type ReceivePutawayFormValues,
} from '../schemas/operationalSchemas';

interface ReceivePutawayModalProps {
  open: boolean;
  onClose: () => void;
  defaultLocationId?: string;
}

export function ReceivePutawayModal({
  open,
  onClose,
  defaultLocationId,
}: ReceivePutawayModalProps) {
  const { t } = useTranslation();
  const { pushToast } = useToast();
  const formId = useId();
  const locationsQuery = useLocations();
  const productsQuery = useProducts();
  const receiveMutation = useReceivePutaway();
  const [submitError, setSubmitError] = useState<string | null>(null);

  const {
    control,
    register,
    handleSubmit,
    reset,
    formState: { errors },
  } = useForm<ReceivePutawayFormValues>({
    resolver: zodResolver(receivePutawaySchema),
    defaultValues: {
      location_id: defaultLocationId ?? '',
      product_id: '',
      batch_no: '',
      expiry_date: '',
      qty: 10,
      reference_id: '',
      notes: '',
    },
  });

  const selectedLocationId = useWatch({ control, name: 'location_id' });
  const watchedQty = useWatch({ control, name: 'qty' });

  useEffect(() => {
    if (open) {
      setSubmitError(null);
      reset({
        location_id: defaultLocationId ?? '',
        product_id: '',
        batch_no: '',
        expiry_date: '',
        qty: 10,
        reference_id: '',
        notes: '',
      });
    }
  }, [open, defaultLocationId, reset]);

  const storageLocations = useMemo(
    () => (locationsQuery.data ?? []).filter((loc) => loc.location_type === 'STORAGE'),
    [locationsQuery.data],
  );
  const products = productsQuery.data ?? [];

  const selectedLocation = useMemo(
    () => storageLocations.find((loc) => loc.id === selectedLocationId),
    [storageLocations, selectedLocationId],
  );
  const exceedsCapacity =
    selectedLocation !== undefined && Number(watchedQty ?? 0) > selectedLocation.available_capacity;

  const onSubmit = async (values: ReceivePutawayFormValues) => {
    setSubmitError(null);
    try {
      const res = await receiveMutation.mutateAsync({
        location_id: values.location_id,
        product_id: values.product_id,
        batch_no: values.batch_no.trim(),
        expiry_date: values.expiry_date ? values.expiry_date : null,
        qty: values.qty,
        reference_id: values.reference_id?.trim() || undefined,
        notes: values.notes?.trim() || undefined,
      });
      const batchNo = res.batch.batch_no;
      onClose();
      pushToast(
        'success',
        t('operations.receive.successToast', {
          qty: values.qty,
          batchNo,
        }),
      );
    } catch (err) {
      setSubmitError(formatApiError(err, t));
    }
  };

  return (
    <Dialog
      open={open}
      onClose={onClose}
      title={t('operations.receive.title')}
      subtitle={t('operations.receive.subtitle')}
      closeLabel={t('common.close')}
      footer={
        <div className="flex items-center justify-end gap-2">
          <Button variant="secondary" onClick={onClose}>
            {t('common.cancel')}
          </Button>
          <Button
            type="submit"
            form={formId}
            variant="primary"
            loading={receiveMutation.isPending}
          >
            <PackagePlus className="h-4 w-4 shrink-0" aria-hidden="true" />
            {t('operations.receive.submit')}
          </Button>
        </div>
      }
    >
      <form id={formId} noValidate onSubmit={handleSubmit(onSubmit)} className="space-y-4">
        {submitError ? <InlineAlert tone="error" message={submitError} /> : null}

        <Select
          label={t('operations.receive.productLabel')}
          error={errors.product_id?.message ? t(errors.product_id.message) : undefined}
          data-autofocus="true"
          {...register('product_id')}
        >
          <option value="">{t('operations.receive.selectProduct')}</option>
          {products.map((p) => (
            <option key={p.id} value={p.id}>
              {p.sku} — {p.name}
            </option>
          ))}
        </Select>

        <Select
          label={t('operations.receive.locationLabel')}
          error={errors.location_id?.message ? t(errors.location_id.message) : undefined}
          {...register('location_id')}
        >
          <option value="">{t('operations.receive.selectLocation')}</option>
          {storageLocations.map((loc) => (
            <option key={loc.id} value={loc.id}>
              {loc.code} (
              {t('operations.receive.locationCapacityHint', {
                available: loc.available_capacity,
                max: loc.max_capacity,
              })}
              )
            </option>
          ))}
        </Select>

        <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
          <Input
            label={t('operations.receive.batchNoLabel')}
            placeholder="LOT-2026-001"
            error={errors.batch_no?.message ? t(errors.batch_no.message) : undefined}
            {...register('batch_no')}
          />
          <Input
            type="number"
            min={1}
            step={1}
            label={t('operations.receive.qtyLabel')}
            className="font-mono tabular-nums"
            error={errors.qty?.message ? t(errors.qty.message) : undefined}
            {...register('qty')}
          />
        </div>

        {exceedsCapacity && selectedLocation ? (
          <div className="flex items-start gap-2 rounded-md border border-[var(--status-warning)]/35 bg-[var(--status-warning-bg)] px-3 py-2 text-xs text-[var(--status-warning)]">
            <AlertTriangle className="h-4 w-4 shrink-0 mt-0.5" aria-hidden="true" />
            <span>
              {t('operations.receive.capacityWarning', {
                available: selectedLocation.available_capacity,
                code: selectedLocation.code,
              })}
            </span>
          </div>
        ) : null}

        <Input
          type="date"
          label={t('operations.receive.expiryLabel')}
          hint={t('operations.receive.expiryHint')}
          className="font-mono tabular-nums"
          error={errors.expiry_date?.message ? t(errors.expiry_date.message) : undefined}
          {...register('expiry_date')}
        />

        <details className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface-elevated)] px-3 py-2.5">
          <summary className="cursor-pointer text-xs font-medium text-[var(--text-secondary)] select-none focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--accent-primary)] rounded-sm">
            {t('operations.receive.optionalGroup')}
          </summary>
          <div className="mt-3 space-y-3">
            <Input
              label={t('operations.receive.referenceLabel')}
              placeholder="RCV-2026-001"
              error={errors.reference_id?.message ? t(errors.reference_id.message) : undefined}
              {...register('reference_id')}
            />
            <Input
              label={t('operations.receive.notesLabel')}
              placeholder={t('operations.receive.notesPlaceholder')}
              error={errors.notes?.message ? t(errors.notes.message) : undefined}
              {...register('notes')}
            />
          </div>
        </details>
      </form>
    </Dialog>
  );
}
