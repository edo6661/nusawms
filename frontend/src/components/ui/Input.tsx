import { forwardRef, useId, type InputHTMLAttributes } from 'react';
import { cn } from '../../lib/cn';

export interface InputProps extends InputHTMLAttributes<HTMLInputElement> {
  label?: string;
  error?: string;
  hint?: string;
}

export const Input = forwardRef<HTMLInputElement, InputProps>(
  ({ label, error, hint, id, className, 'aria-describedby': describedBy, ...props }, ref) => {
    const generatedId = useId();
    const inputId = id ?? generatedId;
    const messageId = `${inputId}-msg`;
    const hasMessage = Boolean(error || hint);

    return (
      <div className="space-y-1">
        {label ? (
          <label
            htmlFor={inputId}
            className="block text-xs font-medium text-[var(--text-secondary)]"
          >
            {label}
          </label>
        ) : null}
        <input
          ref={ref}
          id={inputId}
          aria-invalid={error ? 'true' : undefined}
          aria-describedby={
            hasMessage ? cn(describedBy, messageId) : describedBy
          }
          className={cn(
            'h-9 w-full rounded-md border bg-[var(--bg-surface)] px-3 text-sm text-[var(--text-primary)] placeholder:text-[var(--text-muted)] transition-colors',
            'focus-visible:outline-2 focus-visible:outline-offset-0 focus-visible:outline-[var(--accent-primary)]',
            error
              ? 'border-[var(--status-critical)]'
              : 'border-[var(--border-strong)] hover:border-[var(--text-muted)]',
            className,
          )}
          {...props}
        />
        {error ? (
          <p id={messageId} role="alert" className="text-xs text-[var(--status-critical)]">
            {error}
          </p>
        ) : hint ? (
          <p id={messageId} className="text-[11px] text-[var(--text-muted)]">
            {hint}
          </p>
        ) : null}
      </div>
    );
  },
);

Input.displayName = 'Input';
