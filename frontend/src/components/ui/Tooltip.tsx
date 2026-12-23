import { useCallback, useEffect, useId, useRef, useState, type ReactNode } from 'react';
import { cn } from '../../lib/cn';

export interface TooltipProps {
  content: string;
  children: ReactNode;
  className?: string;
}

interface TooltipCoords {
  top: number;
  left: number;
  placement: 'top' | 'bottom';
}

export function Tooltip({ content, children, className }: TooltipProps) {
  const triggerRef = useRef<HTMLSpanElement>(null);
  const tooltipId = useId();
  const [visible, setVisible] = useState(false);
  const [coords, setCoords] = useState<TooltipCoords | null>(null);

  const computePosition = useCallback(() => {
    const el = triggerRef.current;
    if (!el) return;
    const rect = el.getBoundingClientRect();
    // flip below trigger when near top of viewport or sticky table header
    const placement: 'top' | 'bottom' = rect.top < 110 ? 'bottom' : 'top';
    const halfMax = 110;
    const rawCenter = rect.left + rect.width / 2;
    const clampedLeft = Math.min(
      Math.max(rawCenter, halfMax / 2 + 8),
      window.innerWidth - halfMax / 2 - 8,
    );
    setCoords({
      top: placement === 'top' ? rect.top - 8 : rect.bottom + 8,
      left: clampedLeft,
      placement,
    });
  }, []);

  const show = () => {
    computePosition();
    setVisible(true);
  };

  const hide = () => setVisible(false);

  useEffect(() => {
    if (!visible) return;
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') setVisible(false);
    };
    const onScrollOrResize = () => setVisible(false);
    window.addEventListener('keydown', onKeyDown);
    window.addEventListener('scroll', onScrollOrResize, true);
    window.addEventListener('resize', onScrollOrResize);
    return () => {
      window.removeEventListener('keydown', onKeyDown);
      window.removeEventListener('scroll', onScrollOrResize, true);
      window.removeEventListener('resize', onScrollOrResize);
    };
  }, [visible]);

  return (
    <span
      ref={triggerRef}
      aria-describedby={visible ? tooltipId : undefined}
      onMouseEnter={show}
      onMouseLeave={hide}
      onFocus={show}
      onBlur={hide}
      className={cn('inline-flex', className)}
    >
      {children}
      {visible && coords ? (
        <span
          id={tooltipId}
          role="tooltip"
          style={{
            top: coords.top,
            left: coords.left,
            transform:
              coords.placement === 'top'
                ? 'translate(-50%, -100%)'
                : 'translate(-50%, 0)',
          }}
          className="pointer-events-none fixed z-50 whitespace-nowrap rounded-md border border-[var(--border-strong)] bg-[var(--bg-surface-elevated)] px-2 py-1 text-[11px] font-medium text-[var(--text-primary)] shadow-md"
        >
          {content}
        </span>
      ) : null}
    </span>
  );
}
