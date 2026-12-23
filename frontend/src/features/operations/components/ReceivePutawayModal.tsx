import { useEffect, useState } from 'react';
import { useForm } from 'react-hook-form';
import { zodResolver } from '@hookform/resolvers/zod';
import { useTranslation } from 'react-i18next';
import { PackagePlus } from 'lucide-react';
import { formatApiError } from '../../../lib/error-i18n';
import { Button } from '../../../components/ui/Button';
import { Dialog } from '../../../components/ui/Dialog';
import { InlineAlert } from '../../../components/ui/InlineAlert';
import { Input } from '../../../components/ui/Input';
import { Select } from '../../../components/ui/Select';
import { useToast } from '../../../components/ui/Toast';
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
  const locationsQuery = useLocations();
  const productsQuery = useProducts();
  const receiveMutation = useReceivePutaway();
  const [submitError, setSubmitError] = useState<string | null>(null);

  const {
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

  const storageLocations = (locationsQuery.data ?? []).filter(
    (loc) => loc.location_type === 'STORAGE',
  );
  const products = productsQuery.data ?? [];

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
      pushToast(
        'success',
        t('operations.receive.successToast', {
          qty: values.qty,
          batchNo: res.batch.batch_no,
        }),
      );
      onClose();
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
    >
      <form onSubmit={handleSubmit(onSubmit)} className="space-y-4">
        {submitError ? <InlineAlert tone="error" message={submitError} /> : null}

        <Select
          label={t('operations.receive.productLabel')}
          error={errors.product_id?.message ? t(errors.product_id.message) : undefined}
          autoFocus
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
              {loc.code} ({t('operations.receive.locationCapacityHint', {
                available: loc.available_capacity,
                max: loc.max_capacity,
              })})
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

        <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
          <Input
            type="date"
            label={t('operations.receive.expiryLabel')}
            hint={t('operations.receive.expiryHint')}
            className="font-mono tabular-nums"
            error={errors.expiry_date?.message ? t(errors.expiry_date.message) : undefined}
            {...register('expiry_date')}
          />
          <Input
            label={t('operations.receive.referenceLabel')}
            placeholder="RCV-2026-001"
            error={errors.reference_id?.message ? t(errors.reference_id.message) : undefined}
            {...register('reference_id')}
          />
        </div>

        <Input
          label={t('operations.receive.notesLabel')}
          placeholder={t('operations.receive.notesPlaceholder')}
          error={errors.notes?.message ? t(errors.notes.message) : undefined}
          {...register('notes')}
        />

        <div className="flex items-center justify-end gap-2 pt-2 border-t border-[var(--border-subtle)]">
          <Button variant="secondary" onClick={onClose}>
            {t('common.cancel')}
          </Button>
          <Button type="submit" variant="primary" loading={receiveMutation.isPending}>
            <PackagePlus className="h-4 w-4" aria-hidden="true" />
            {t('operations.receive.submit')}
          </Button>
        </div>
      </form>
    </Dialog>
  );
}
