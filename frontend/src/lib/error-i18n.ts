import type { TFunction } from 'i18next';
import { ApiClientError } from './api-client';

export function formatApiError(err: unknown, t: TFunction): string {
  if (err instanceof ApiClientError) {
    const key = `errors.${err.code}`;
    const details = err.details ?? {};
    const translated = t(key, {
      ...details,
      code: err.code,
      reason: (details.reason as string | undefined) || err.message,
      defaultValue: '',
    });
    if (translated) return translated;
    return t('errors.GENERIC', { code: err.code });
  }
  return t('errors.INTERNAL_ERROR');
}
