import type { ReactNode } from 'react';
import { cn } from '../../lib/cn';

export type BadgeTone = 'neutral' | 'normal' | 'warning' | 'critical' | 'hold' | 'accent';

const toneStyles: Record<BadgeTone, string> = {
  neutral:
    'bg-[var(--bg-surface-elevated)] text-[var(--text-secondary)] border-[var(--border-subtle)]',
  normal:
    'bg-[var(--status-normal-bg)] text-[var(--status-normal)] border-[var(--status-normal)]/25',
  warning:
    'bg-[var(--status-warning-bg)] text-[var(--status-warning)] border-[var(--status-warning)]/25',
  critical:
    'bg-[var(--status-critical-bg)] text-[var(--status-critical)] border-[var(--status-critical)]/25',
  hold:
    'bg-[var(--status-hold-bg)] text-[var(--status-hold)] border-[var(--status-hold)]/25',
  accent:
    'bg-[var(--accent-primary)]/12 text-[var(--accent-primary)] border-[var(--accent-primary)]/25',
};

export interface BadgeProps {
  tone?: BadgeTone;
  className?: string;
  children: ReactNode;
}

export function Badge({ tone = 'neutral', className, children }: BadgeProps) {
  return (
    <span
      className={cn(
        'inline-flex items-center gap-1 rounded px-1.5 py-0.5 text-[11px] font-medium leading-tight border whitespace-nowrap',
        toneStyles[tone],
        className,
      )}
    >
      {children}
    </span>
  );
}
