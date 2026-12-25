import type { ApiErrorEnvelope, ApiSuccessEnvelope, PaginationMeta } from '../types/api';

const BASE_URL = (import.meta.env.VITE_API_URL as string | undefined) || '/api/v1';

export function getBackendRootUrl(): string {
  return BASE_URL.replace(/\/api\/v1\/?$/, '');
}

export class ApiClientError extends Error {
  readonly code: string;
  readonly status: number;
  readonly details?: Record<string, unknown>;
  readonly traceId?: string;

  constructor(
    code: string,
    message: string,
    status: number,
    details?: Record<string, unknown>,
    traceId?: string,
  ) {
    super(message);
    this.name = 'ApiClientError';
    this.code = code;
    this.status = status;
    this.details = details;
    this.traceId = traceId;
  }
}

export interface ApiResult<T> {
  data: T;
  meta?: PaginationMeta;
  traceId: string;
}

export async function apiRequest<T>(
  path: string,
  init: RequestInit = {},
): Promise<ApiResult<T>> {
  const url = `${BASE_URL}${path.startsWith('/') ? path : `/${path}`}`;
  const headers = new Headers(init.headers);
  if (init.body && !headers.has('Content-Type')) {
    headers.set('Content-Type', 'application/json');
  }

  let res: Response;
  try {
    res = await fetch(url, { ...init, headers });
  } catch {
    throw new ApiClientError('NETWORK_ERROR', 'Network request failed', 0);
  }

  let parsed: ApiSuccessEnvelope<T> | ApiErrorEnvelope | null = null;
  try {
    parsed = (await res.json()) as ApiSuccessEnvelope<T> | ApiErrorEnvelope;
  } catch {
    throw new ApiClientError('INTERNAL_ERROR', `HTTP ${res.status}`, res.status);
  }

  if (!res.ok || !parsed || !parsed.success) {
    const errEnv = parsed as ApiErrorEnvelope | null;
    const code = errEnv?.error?.code || 'INTERNAL_ERROR';
    const msg = errEnv?.error?.message || `HTTP ${res.status}`;
    throw new ApiClientError(code, msg, res.status, errEnv?.error?.details, errEnv?.trace_id);
  }

  return {
    data: parsed.data,
    meta: parsed.meta,
    traceId: parsed.trace_id,
  };
}
