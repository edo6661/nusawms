import { forwardRef, useId, type SelectHTMLAttributes } from 'react';
import { cn } from '../../lib/cn';

export interface SelectProps extends SelectHTMLAttributes<HTMLSelectElement> {
  label?: string;
  error?: string;
  hint?: string;
}

export const Select = forwardRef<HTMLSelectElement, SelectProps>(
  ({ label, error, hint, id, className, children, 'aria-describedby': describedBy, ...props }, ref) => {
    const generatedId = useId();
    const selectId = id ?? generatedId;
    const messageId = `${selectId}-msg`;
    const hasMessage = Boolean(error || hint);

    return (
      <div className="space-y-1">
        {label ? (
          <label
            htmlFor={selectId}
            className="block text-xs font-medium text-[var(--text-secondary)]"
          >
            {label}
          </label>
        ) : null}
        <select
          ref={ref}
          id={selectId}
          aria-invalid={error ? 'true' : undefined}
          aria-describedby={
            hasMessage ? cn(describedBy, messageId) : describedBy
          }
          className={cn(
            'h-9 w-full rounded-md border bg-[var(--bg-surface)] px-2.5 text-sm text-[var(--text-primary)] transition-colors',
            'focus-visible:outline-2 focus-visible:outline-offset-0 focus-visible:outline-[var(--accent-primary)]',
            error
              ? 'border-[var(--status-critical)]'
              : 'border-[var(--border-strong)] hover:border-[var(--text-muted)]',
            className,
          )}
          {...props}
        >
          {children}
        </select>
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

Select.displayName = 'Select';
