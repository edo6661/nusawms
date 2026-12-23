import { useCallback, useEffect, useState } from 'react';

const URL_CHANGE_EVENT = 'nusawms:urlchange';

function readSearchParams(): URLSearchParams {
  if (typeof window === 'undefined') return new URLSearchParams();
  return new URLSearchParams(window.location.search);
}

export function useUrlSearchParams() {
  const [params, setParams] = useState<URLSearchParams>(readSearchParams);

  useEffect(() => {
    const sync = () => setParams(readSearchParams());
    window.addEventListener('popstate', sync);
    window.addEventListener(URL_CHANGE_EVENT, sync);
    return () => {
      window.removeEventListener('popstate', sync);
      window.removeEventListener(URL_CHANGE_EVENT, sync);
    };
  }, []);

  const updateParams = useCallback(
    (
      updates: Record<string, string | null | undefined>,
      options?: { push?: boolean },
    ) => {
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
      if (options?.push) {
        window.history.pushState(null, '', nextUrl);
      } else {
        window.history.replaceState(null, '', nextUrl);
      }
      setParams(next);
      window.dispatchEvent(new Event(URL_CHANGE_EVENT));
    },
    [],
  );

  return [params, updateParams] as const;
}
