import { useCallback, useEffect, useRef, useState, type ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { AlertCircle, CheckCircle2, X } from 'lucide-react';
import { cn } from '../../lib/cn';
import { ToastContext } from './useToast';

interface ToastItem {
  id: number;
  tone: 'success' | 'error';
  message: string;
}

export function ToastProvider({ children }: { children: ReactNode }) {
  const { t } = useTranslation();
  const [toasts, setToasts] = useState<ToastItem[]>([]);
  const timersRef = useRef<Map<number, number>>(new Map());
  const containerRef = useRef<HTMLDivElement>(null);
  const lastPromotedIdRef = useRef<number | null>(null);

  const dismiss = useCallback((id: number) => {
    const timer = timersRef.current.get(id);
    if (timer !== undefined) {
      window.clearTimeout(timer);
      timersRef.current.delete(id);
    }
    setToasts((prev) => prev.filter((item) => item.id !== id));
  }, []);

  useEffect(() => {
    const timers = timersRef.current;
    return () => {
      for (const timer of timers.values()) {
        window.clearTimeout(timer);
      }
      timers.clear();
    };
  }, []);

  const latestToastId = toasts.at(-1)?.id ?? null;

  useEffect(() => {
    const el = containerRef.current;
    if (!el || typeof el.showPopover !== 'function') return;

    try {
      if (latestToastId === null) {
        lastPromotedIdRef.current = null;
        if (el.matches(':popover-open')) {
          el.hidePopover();
        }
        return;
      }

      // re-promote to top of top-layer stack so new toasts stay above open <dialog> drawers
      if (lastPromotedIdRef.current !== latestToastId) {
        if (el.matches(':popover-open')) {
          el.hidePopover();
        }
        el.showPopover();
        lastPromotedIdRef.current = latestToastId;
      } else if (!el.matches(':popover-open')) {
        el.showPopover();
      }
    } catch {
      // fallback to fixed z-50 positioning if browser blocks popover transition
    }
  }, [latestToastId]);

  const pushToast = useCallback(
    (tone: 'success' | 'error', message: string) => {
      const id = Date.now() + Math.floor(Math.random() * 1000);
      setToasts((prev) => [...prev.slice(-3), { id, tone, message }]);
      const timer = window.setTimeout(() => dismiss(id), 5000);
      timersRef.current.set(id, timer);
    },
    [dismiss],
  );

  return (
    <ToastContext.Provider value={{ pushToast }}>
      {children}
      <div
        ref={containerRef}
        popover="manual"
        className={cn(
          'fixed top-auto left-auto bottom-4 right-4 z-50 m-0 border-0 bg-transparent p-0 overflow-visible max-w-sm w-[calc(100vw-2rem)] pointer-events-none',
          toasts.length > 0 ? 'flex flex-col gap-2' : 'hidden',
        )}
      >
        {toasts.map((toast) => (
          <div
            key={toast.id}
            role={toast.tone === 'error' ? 'alert' : 'status'}
            aria-live={toast.tone === 'error' ? 'assertive' : 'polite'}
            className={cn(
              'pointer-events-auto flex items-start gap-2.5 rounded-lg border px-3.5 py-2.5 text-xs shadow-lg',
              toast.tone === 'error'
                ? 'border-[var(--status-critical)]/30 bg-[var(--status-critical-bg)] text-[var(--status-critical)]'
                : 'border-[var(--status-normal)]/30 bg-[var(--status-normal-bg)] text-[var(--status-normal)]',
            )}
          >
            {toast.tone === 'error' ? (
              <AlertCircle className="h-4 w-4 shrink-0 mt-0.5" aria-hidden="true" />
            ) : (
              <CheckCircle2 className="h-4 w-4 shrink-0 mt-0.5" aria-hidden="true" />
            )}
            <span className="flex-1 leading-relaxed">{toast.message}</span>
            <button
              type="button"
              onClick={() => dismiss(toast.id)}
              aria-label={t('common.dismiss')}
              className="rounded p-0.5 opacity-80 hover:opacity-100 cursor-pointer focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--accent-primary)]"
            >
              <X className="h-3.5 w-3.5" aria-hidden="true" />
            </button>
          </div>
        ))}
      </div>
    </ToastContext.Provider>
  );
}
