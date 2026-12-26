import { useEffect, useId, useMemo, useRef, useState } from 'react';
import { useFieldArray, useForm, useWatch } from 'react-hook-form';
import { zodResolver } from '@hookform/resolvers/zod';
import { useTranslation } from 'react-i18next';
import { AlertTriangle, Plus, Send, Trash2 } from 'lucide-react';
import type { OutboundOrderDetail } from '../../../types/api';
import { formatApiError, isOutcomeUnknown } from '../../../lib/error-i18n';
import { Button } from '../../../components/ui/Button';
import { Dialog } from '../../../components/ui/Dialog';
import { IconButton } from '../../../components/ui/IconButton';
import { InlineAlert } from '../../../components/ui/InlineAlert';
import { Input } from '../../../components/ui/Input';
import { Select } from '../../../components/ui/Select';
import { useToast } from '../../../components/ui/useToast';
import { useCreateOutboundOrder, useProducts } from '../hooks/useOperations';
import {
  createOutboundSchema,
  type CreateOutboundFormValues,
} from '../schemas/operationalSchemas';

interface CreateOutboundModalProps {
  open: boolean;
  onClose: () => void;
  onCreated?: (order: OutboundOrderDetail) => void;
}

export function CreateOutboundModal({ open, onClose, onCreated }: CreateOutboundModalProps) {
  const { t } = useTranslation();
  const { pushToast } = useToast();
  const formId = useId();
  const productsQuery = useProducts();
  const createMutation = useCreateOutboundOrder();
  const [submitError, setSubmitError] = useState<string | null>(null);
  const idempotencyKeyRef = useRef<string>(crypto.randomUUID());
  const outcomeUnknownRef = useRef(false);

  const {
    control,
    register,
    handleSubmit,
    reset,
    formState: { errors },
  } = useForm<CreateOutboundFormValues>({
    resolver: zodResolver(createOutboundSchema),
    defaultValues: {
      items: [{ product_id: '', qty_requested: 1 }],
    },
  });

  const { fields, append, remove } = useFieldArray({
    control,
    name: 'items',
  });

  const watchedItems = useWatch({ control, name: 'items' });

  useEffect(() => {
    if (open) {
      // closing and reopening after a lost answer still counts as a retry
      if (!outcomeUnknownRef.current) idempotencyKeyRef.current = crypto.randomUUID();
      setSubmitError(null);
      reset({ items: [{ product_id: '', qty_requested: 1 }] });
    }
  }, [open, reset]);

  const products = useMemo(() => productsQuery.data ?? [], [productsQuery.data]);

  const productById = useMemo(
    () => new Map(products.map((product) => [product.id, product])),
    [products],
  );

  const hasDuplicateSku = useMemo(() => {
    const seen = new Set<string>();
    for (const item of watchedItems ?? []) {
      if (!item?.product_id) continue;
      if (seen.has(item.product_id)) return true;
      seen.add(item.product_id);
    }
    return false;
  }, [watchedItems]);

  const onSubmit = async (values: CreateOutboundFormValues) => {
    setSubmitError(null);
    const requestKey = idempotencyKeyRef.current;
    try {
      const order = await createMutation.mutateAsync({
        payload: {
          items: values.items.map((item) => ({
            product_id: item.product_id,
            qty_requested: item.qty_requested,
          })),
        },
        idempotencyKey: requestKey,
      });
      outcomeUnknownRef.current = false;
      const orderNo = order.order_no;
      onCreated?.(order);
      onClose();
      pushToast(
        'success',
        t('operations.outbound.createSuccessToast', { orderNo }),
      );
    } catch (err) {
      // keep the key while the outcome is unknown, so a retry cannot create a second order
      outcomeUnknownRef.current = isOutcomeUnknown(err);
      if (!outcomeUnknownRef.current) idempotencyKeyRef.current = crypto.randomUUID();
      setSubmitError(formatApiError(err, t));
    }
  };

  return (
    <Dialog
      open={open}
      onClose={onClose}
      title={t('operations.outbound.createTitle')}
      subtitle={t('operations.outbound.createSubtitle')}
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
            loading={createMutation.isPending}
          >
            <Send className="h-4 w-4 shrink-0" aria-hidden="true" />
            {t('operations.outbound.createSubmit')}
          </Button>
        </div>
      }
    >
      <form id={formId} noValidate onSubmit={handleSubmit(onSubmit)} className="space-y-4">
        {submitError ? <InlineAlert tone="error" message={submitError} /> : null}

        {hasDuplicateSku ? (
          <div className="flex items-start gap-2 rounded-md border border-[var(--status-warning)]/35 bg-[var(--status-warning-bg)] px-3 py-2 text-xs text-[var(--status-warning)]">
            <AlertTriangle className="h-4 w-4 shrink-0 mt-0.5" aria-hidden="true" />
            <span>{t('operations.outbound.duplicateSkuWarning')}</span>
          </div>
        ) : null}

        <div className="space-y-2.5">
          {fields.map((field, index) => {
            const currentItem = watchedItems?.[index];
            const selectedProduct = currentItem?.product_id
              ? productById.get(currentItem.product_id)
              : undefined;
            const qtyVal = Number(currentItem?.qty_requested ?? 0);
            const overStock =
              selectedProduct !== undefined && qtyVal > selectedProduct.total_available;

            return (
              <div
                key={field.id}
                className="space-y-2 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface-elevated)] p-2.5"
              >
                <div className="grid grid-cols-1 sm:grid-cols-[1fr_96px_auto] items-start gap-2">
                  <Select
                    label={t('operations.outbound.skuLabel')}
                    data-autofocus={index === 0 ? 'true' : undefined}
                    error={
                      errors.items?.[index]?.product_id?.message
                        ? t(errors.items[index].product_id.message)
                        : undefined
                    }
                    {...register(`items.${index}.product_id`)}
                  >
                    <option value="">{t('operations.outbound.selectSku')}</option>
                    {products.map((p) => (
                      <option key={p.id} value={p.id}>
                        {p.sku} — {p.name} ({t('operations.outbound.availCount', { count: p.total_available })})
                      </option>
                    ))}
                  </Select>

                  <div className="grid grid-cols-[1fr_auto] sm:contents items-end gap-2">
                    <Input
                      type="number"
                      min={1}
                      step={1}
                      label={t('operations.outbound.qtyLabel')}
                      className="font-mono tabular-nums"
                      error={
                        errors.items?.[index]?.qty_requested?.message
                          ? t(errors.items[index].qty_requested.message)
                          : undefined
                      }
                      {...register(`items.${index}.qty_requested`)}
                    />

                    <div className="sm:pt-5">
                      <IconButton
                        label={t('operations.outbound.removeLine')}
                        disabled={fields.length <= 1}
                        onClick={() => remove(index)}
                      >
                        <Trash2 className="h-4 w-4 text-[var(--status-critical)]" aria-hidden="true" />
                      </IconButton>
                    </div>
                  </div>
                </div>

                {overStock && selectedProduct ? (
                  <p className="text-[11px] font-medium text-[var(--status-warning)]">
                    {t('operations.outbound.overStockWarning', {
                      available: selectedProduct.total_available,
                    })}
                  </p>
                ) : null}
              </div>
            );
          })}
        </div>

        <div className="flex flex-wrap items-center justify-between gap-2">
          <Button
            size="sm"
            variant="secondary"
            onClick={() => append({ product_id: '', qty_requested: 1 })}
          >
            <Plus className="h-3.5 w-3.5" aria-hidden="true" />
            {t('operations.outbound.addLine')}
          </Button>
          <span className="font-mono text-[11px] text-[var(--text-muted)]">
            {t('operations.outbound.fefoTag')}
          </span>
        </div>
      </form>
    </Dialog>
  );
}
