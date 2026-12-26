import { z } from 'zod';

const MAX_QTY = 1_000_000;

export const receivePutawaySchema = z.object({
  location_id: z.string().min(1, 'validation.required'),
  product_id: z.string().min(1, 'validation.required'),
  batch_no: z
    .string()
    .trim()
    .min(1, 'validation.required')
    .max(64, 'validation.maxBatchNo'),
  expiry_date: z
    .string()
    .trim()
    .refine((v) => v === '' || /^\d{4}-\d{2}-\d{2}$/.test(v), 'validation.invalidDate'),
  qty: z.coerce
    .number()
    .int('validation.integer')
    .positive('validation.positiveInt')
    .max(MAX_QTY, 'validation.maxQty'),
  reference_id: z.string().trim().max(128, 'validation.maxRef').optional().or(z.literal('')),
  notes: z.string().trim().max(255, 'validation.maxNotes').optional().or(z.literal('')),
});

export type ReceivePutawayFormValues = z.infer<typeof receivePutawaySchema>;

export const opnameSchema = z.object({
  qty_on_hand: z.coerce
    .number()
    .int('validation.integer')
    .min(0, 'validation.nonNegativeInt')
    .max(MAX_QTY, 'validation.maxQty'),
  notes: z.string().trim().max(255, 'validation.maxNotes').optional().or(z.literal('')),
});

export type OpnameFormValues = z.infer<typeof opnameSchema>;

export const createOutboundSchema = z.object({
  items: z
    .array(
      z.object({
        product_id: z.string().min(1, 'validation.required'),
        qty_requested: z.coerce
          .number()
          .int('validation.integer')
          .positive('validation.positiveInt')
          .max(MAX_QTY, 'validation.maxQty'),
      }),
    )
    .min(1, 'validation.minOneItem'),
});

export type CreateOutboundFormValues = z.infer<typeof createOutboundSchema>;
