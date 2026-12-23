import { AlertCircle, CheckCircle2 } from 'lucide-react';
import { cn } from '../../lib/cn';

export interface InlineAlertProps {
  tone?: 'error' | 'success';
  message: string;
  className?: string;
}

export function InlineAlert({ tone = 'error', message, className }: InlineAlertProps) {
  const isError = tone === 'error';
  return (
    <div
      role={isError ? 'alert' : 'status'}
      className={cn(
        'flex items-start gap-2 rounded-md border px-3 py-2 text-xs leading-relaxed',
        isError
          ? 'border-[var(--status-critical)]/30 bg-[var(--status-critical-bg)] text-[var(--status-critical)]'
          : 'border-[var(--status-normal)]/30 bg-[var(--status-normal-bg)] text-[var(--status-normal)]',
        className,
      )}
    >
      {isError ? (
        <AlertCircle className="h-4 w-4 shrink-0 mt-0.5" aria-hidden="true" />
      ) : (
        <CheckCircle2 className="h-4 w-4 shrink-0 mt-0.5" aria-hidden="true" />
      )}
      <span>{message}</span>
    </div>
  );
}
