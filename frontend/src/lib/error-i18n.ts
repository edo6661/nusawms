import type { TFunction } from 'i18next';
import { ApiClientError } from './api-client';

const TRANSITION_REASONS = ['ACTIVE_RESERVATIONS', 'SIBLING_BATCH_EXISTS', 'ALREADY_IN_STATUS'];

function messageKey(code: string, details: Record<string, unknown>): string {
  const reason = String(details.reason_code ?? '');
  if (code === 'INVALID_STATE_TRANSITION' && TRANSITION_REASONS.includes(reason)) {
    return `INVALID_STATE_${reason}`;
  }
  if (code === 'COURIER_UNAVAILABLE' && details.mode !== 'HEALTHY') return 'COURIER_SIMULATED';
  return code;
}

// the server may have saved the change even though no usable answer came back
export function isOutcomeUnknown(err: unknown): boolean {
  return !(err instanceof ApiClientError) || err.status === 0 || err.status >= 500;
}

export function formatApiError(err: unknown, t: TFunction): string {
  if (err instanceof ApiClientError) {
    const details = err.details ?? {};
    const key = `errors.${messageKey(err.code, details)}`;
    const translated = t(key, {
      ...details,
      resource: t(`errors.resources.${String(details.resource)}`, {
        defaultValue: t('errors.resources.record'),
      }),
      code: err.code,
      reason: (details.reason as string | undefined) || err.message,
      defaultValue: '',
    });
    if (translated) return translated;
    return t('errors.GENERIC', { code: err.code });
  }
  return t('errors.INTERNAL_ERROR');
}
