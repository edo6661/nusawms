import { useCallback, useEffect, useState } from 'react';

function readSearchParams(): URLSearchParams {
  if (typeof window === 'undefined') return new URLSearchParams();
  return new URLSearchParams(window.location.search);
}

export function useUrlSearchParams() {
  const [params, setParams] = useState<URLSearchParams>(readSearchParams);

  useEffect(() => {
    const onPopState = () => setParams(readSearchParams());
    window.addEventListener('popstate', onPopState);
    return () => window.removeEventListener('popstate', onPopState);
  }, []);

  const updateParams = useCallback((updates: Record<string, string | null | undefined>) => {
    const next = readSearchParams();
    for (const [key, value] of Object.entries(updates)) {
      if (value === null || value === undefined || value === '') {
        next.delete(key);
      } else {
        next.set(key, value);
      }
    }
    const search = next.toString();
    const nextUrl = `${window.location.pathname}${search ? `?${search}` : ''}${window.location.hash}`;
    window.history.replaceState(null, '', nextUrl);
    setParams(next);
  }, []);

  return [params, updateParams] as const;
}
