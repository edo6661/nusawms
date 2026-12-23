import { useEffect, useRef, useState } from 'react';
import { useFieldArray, useForm } from 'react-hook-form';
import { zodResolver } from '@hookform/resolvers/zod';
import { useTranslation } from 'react-i18next';
import { Plus, Send, Trash2 } from 'lucide-react';
import type { OutboundOrderDetail } from '../../../types/api';
import { formatApiError } from '../../../lib/error-i18n';
import { Button } from '../../../components/ui/Button';
import { Dialog } from '../../../components/ui/Dialog';
import { IconButton } from '../../../components/ui/IconButton';
import { InlineAlert } from '../../../components/ui/InlineAlert';
import { Input } from '../../../components/ui/Input';
import { Select } from '../../../components/ui/Select';
import { useToast } from '../../../components/ui/Toast';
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
  const productsQuery = useProducts();
  const createMutation = useCreateOutboundOrder();
  const [submitError, setSubmitError] = useState<string | null>(null);
  const idempotencyKeyRef = useRef<string>(crypto.randomUUID());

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

  useEffect(() => {
    if (open) {
      idempotencyKeyRef.current = crypto.randomUUID();
      setSubmitError(null);
      reset({ items: [{ product_id: '', qty_requested: 1 }] });
    }
  }, [open, reset]);

  const products = productsQuery.data ?? [];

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
      pushToast(
        'success',
        t('operations.outbound.createSuccessToast', { orderNo: order.order_no }),
      );
      onCreated?.(order);
      onClose();
    } catch (err) {
      // Regenerate key after non-network rejection so next corrected submit gets a fresh key
      idempotencyKeyRef.current = crypto.randomUUID();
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
    >
      <form onSubmit={handleSubmit(onSubmit)} className="space-y-4">
        {submitError ? <InlineAlert tone="error" message={submitError} /> : null}

        <div className="space-y-2.5">
          {fields.map((field, index) => (
            <div
              key={field.id}
              className="grid grid-cols-[1fr_92px_auto] items-start gap-2 rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface-elevated)] p-2.5"
            >
              <Select
                label={index === 0 ? t('operations.outbound.skuLabel') : undefined}
                aria-label={t('operations.outbound.skuLabel')}
                autoFocus={index === 0}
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

              <Input
                type="number"
                min={1}
                step={1}
                label={index === 0 ? t('operations.outbound.qtyLabel') : undefined}
                aria-label={t('operations.outbound.qtyLabel')}
                className="font-mono tabular-nums"
                error={
                  errors.items?.[index]?.qty_requested?.message
                    ? t(errors.items[index].qty_requested.message)
                    : undefined
                }
                {...register(`items.${index}.qty_requested`)}
              />

              <div className={index === 0 ? 'pt-5' : 'pt-0.5'}>
                <IconButton
                  label={t('operations.outbound.removeLine')}
                  disabled={fields.length <= 1}
                  onClick={() => remove(index)}
                >
                  <Trash2 className="h-4 w-4 text-[var(--status-critical)]" aria-hidden="true" />
                </IconButton>
              </div>
            </div>
          ))}
        </div>

        <div className="flex items-center justify-between gap-2">
          <Button
            size="sm"
            variant="secondary"
            onClick={() => append({ product_id: '', qty_requested: 1 })}
          >
            <Plus className="h-3.5 w-3.5" aria-hidden="true" />
            {t('operations.outbound.addLine')}
          </Button>
          <span className="font-mono text-[10px] text-[var(--text-muted)]">
            FEFO Auto-Allocation
          </span>
        </div>

        <div className="flex items-center justify-end gap-2 pt-2 border-t border-[var(--border-subtle)]">
          <Button variant="secondary" onClick={onClose}>
            {t('common.cancel')}
          </Button>
          <Button type="submit" variant="primary" loading={createMutation.isPending}>
            <Send className="h-4 w-4" aria-hidden="true" />
            {t('operations.outbound.createSubmit')}
          </Button>
        </div>
      </form>
    </Dialog>
  );
}
