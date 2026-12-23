import { useCallback, useEffect, useState } from 'react';
import { ApiClientError } from '../../../lib/api-client';

export function useCooldownTimer() {
  const [secondsLeft, setSecondsLeft] = useState(0);

  useEffect(() => {
    if (secondsLeft <= 0) return;
    const timer = window.setInterval(() => {
      setSecondsLeft((prev) => (prev <= 1 ? 0 : prev - 1));
    }, 1000);
    return () => window.clearInterval(timer);
  }, [secondsLeft > 0]); // eslint-disable-line react-hooks/exhaustive-deps

  const start = useCallback((seconds: number) => {
    if (seconds > 0) {
      setSecondsLeft(Math.ceil(seconds));
    }
  }, []);

  const syncFromError = useCallback(
    (err: unknown) => {
      if (err instanceof ApiClientError && err.code === 'COOLDOWN_ACTIVE') {
        const retryAfter = Number(err.details?.retry_after_seconds ?? 10);
        if (!Number.isNaN(retryAfter) && retryAfter > 0) {
          start(retryAfter);
        }
      }
    },
    [start],
  );

  return { secondsLeft, start, syncFromError };
}
