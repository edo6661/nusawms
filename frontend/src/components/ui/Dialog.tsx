import { useEffect, useId, useRef, type ReactNode } from 'react';
import { X } from 'lucide-react';
import { cn } from '../../lib/cn';
import { IconButton } from './IconButton';

export interface DialogProps {
  open: boolean;
  onClose: () => void;
  title: string;
  subtitle?: string;
  closeLabel: string;
  variant?: 'modal' | 'drawer';
  footer?: ReactNode;
  children: ReactNode;
}

export function Dialog({
  open,
  onClose,
  title,
  subtitle,
  closeLabel,
  variant = 'modal',
  footer,
  children,
}: DialogProps) {
  const dialogRef = useRef<HTMLDialogElement>(null);
  const titleId = useId();
  const closingProgrammaticallyRef = useRef(false);

  useEffect(() => {
    const dialog = dialogRef.current;
    if (!dialog) return;

    if (open && !dialog.open) {
      dialog.showModal();
      // focus primary interactive form field on reopen since dialog stays mounted
      const frame = window.requestAnimationFrame(() => {
        const target = dialog.querySelector<HTMLElement>(
          '[data-autofocus], [autofocus], form input:not([type="hidden"]):not([disabled]), form select:not([disabled]), form textarea:not([disabled])',
        );
        target?.focus();
      });
      return () => window.cancelAnimationFrame(frame);
    }

    if (!open && dialog.open) {
      closingProgrammaticallyRef.current = true;
      dialog.close();
      closingProgrammaticallyRef.current = false;
    }
  }, [open]);

  const handleNativeClose = () => {
    if (closingProgrammaticallyRef.current) return;
    onClose();
  };

  // fallback for browsers without native closedby="any" support (e.g. Safari)
  const handleDialogClick = (e: React.MouseEvent<HTMLDialogElement>) => {
    const dialog = dialogRef.current;
    if (!dialog || e.target !== dialog) return;
    const rect = dialog.getBoundingClientRect();
    const inside =
      rect.top <= e.clientY &&
      e.clientY <= rect.top + rect.height &&
      rect.left <= e.clientX &&
      e.clientX <= rect.left + rect.width;
    if (!inside) {
      onClose();
    }
  };

  return (
    <dialog
      ref={dialogRef}
      {...({ closedby: 'any' } as Record<string, string>)}
      aria-labelledby={titleId}
      onClose={handleNativeClose}
      onClick={handleDialogClick}
      className={cn(
        'bg-[var(--bg-surface)] text-[var(--text-primary)] border border-[var(--border-subtle)] p-0 shadow-2xl open:flex open:flex-col',
        variant === 'drawer'
          ? 'ml-auto mr-0 my-0 h-dvh max-h-dvh w-full max-w-xl rounded-none sm:rounded-l-xl border-r-0'
          : 'm-auto w-[calc(100%-1.5rem)] sm:w-[calc(100%-2rem)] max-w-lg rounded-xl max-h-[90dvh]',
      )}
    >
      <div className="flex items-start justify-between gap-3 border-b border-[var(--border-subtle)] bg-[var(--bg-surface-elevated)] px-4 py-3.5 sm:px-5 shrink-0">
        <div className="min-w-0">
          <h2 id={titleId} className="text-base font-semibold tracking-tight truncate">
            {title}
          </h2>
          {subtitle ? (
            <p className="mt-0.5 text-xs text-[var(--text-secondary)] truncate">{subtitle}</p>
          ) : null}
        </div>
        <IconButton label={closeLabel} onClick={onClose} className="shrink-0">
          <X className="h-4 w-4" aria-hidden="true" />
        </IconButton>
      </div>
      <div className="flex-1 overflow-y-auto px-4 py-4 sm:px-5">{children}</div>
      {footer ? (
        <div className="shrink-0 border-t border-[var(--border-subtle)] bg-[var(--bg-surface-elevated)] px-4 py-3 sm:px-5">
          {footer}
        </div>
      ) : null}
    </dialog>
  );
}
