import type { ReactNode } from 'react';
import { ChevronLeft, ChevronRight } from 'lucide-react';
import type { PaginationMeta } from '../../types/api';
import { cn } from '../../lib/cn';
import { Button } from './Button';
import { Skeleton } from './Skeleton';

export interface DataTableColumn<T> {
  key: string;
  header: string;
  align?: 'left' | 'right' | 'center';
  className?: string;
  render: (row: T) => ReactNode;
}

export interface DataTableProps<T> {
  columns: DataTableColumn<T>[];
  rows: T[];
  rowKey: (row: T) => string;
  loading?: boolean;
  emptyMessage: string;
  emptyAction?: ReactNode;
  meta?: PaginationMeta;
  onPageChange?: (page: number) => void;
  pageLabel?: (page: number, totalPages: number, total: number) => string;
  prevLabel?: string;
  nextLabel?: string;
}

const alignClass = {
  left: 'text-left',
  right: 'text-right',
  center: 'text-center',
} as const;

export function DataTable<T>({
  columns,
  rows,
  rowKey,
  loading = false,
  emptyMessage,
  emptyAction,
  meta,
  onPageChange,
  pageLabel,
  prevLabel = 'Prev',
  nextLabel = 'Next',
}: DataTableProps<T>) {
  const totalPages = meta ? Math.max(1, Math.ceil(meta.total / meta.limit)) : 1;
  const currentPage = meta?.page ?? 1;

  return (
    <div className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface)] overflow-hidden">
      <div className="relative">
        <div className="max-h-[540px] overflow-auto">
          <table className="w-full border-collapse text-xs">
            <thead className="sticky top-0 z-10 bg-[var(--bg-surface-elevated)] border-b border-[var(--border-subtle)]">
              <tr>
                {columns.map((col) => (
                  <th
                    key={col.key}
                    scope="col"
                    className={cn(
                      'px-3 py-2.5 font-semibold uppercase tracking-wider text-[11px] text-[var(--text-secondary)] whitespace-nowrap',
                      alignClass[col.align ?? 'left'],
                      col.className,
                    )}
                  >
                    {col.header}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody className="divide-y divide-[var(--border-subtle)]">
              {loading ? (
                [0, 1, 2, 3, 4].map((idx) => (
                  <tr key={idx}>
                    <td colSpan={columns.length} className="px-3 py-2.5">
                      <Skeleton className="h-6 w-full" />
                    </td>
                  </tr>
                ))
              ) : rows.length === 0 ? (
                <tr>
                  <td
                    colSpan={columns.length}
                    className="px-3 py-8 text-center text-sm text-[var(--text-muted)]"
                  >
                    <div className="flex flex-col items-center gap-2.5">
                      <span>{emptyMessage}</span>
                      {emptyAction}
                    </div>
                  </td>
                </tr>
              ) : (
                rows.map((row) => (
                  <tr
                    key={rowKey(row)}
                    className="transition-colors hover:bg-[var(--bg-surface-elevated)]/60"
                  >
                    {columns.map((col) => (
                      <td
                        key={col.key}
                        className={cn(
                          'px-3 py-2.5 align-middle',
                          alignClass[col.align ?? 'left'],
                          col.className,
                        )}
                      >
                        {col.render(row)}
                      </td>
                    ))}
                  </tr>
                ))
              )}
            </tbody>
          </table>
        </div>
        <div
          aria-hidden="true"
          className="pointer-events-none absolute inset-y-0 right-0 w-4 bg-gradient-to-l from-[var(--bg-surface)]/80 to-transparent sm:hidden"
        />
      </div>

      {meta && onPageChange ? (
        <div className="flex flex-wrap items-center justify-between gap-2 border-t border-[var(--border-subtle)] bg-[var(--bg-surface-elevated)] px-3 py-2 text-xs text-[var(--text-secondary)]">
          <span className="font-mono tabular-nums">
            {pageLabel
              ? pageLabel(currentPage, totalPages, meta.total)
              : `${currentPage} / ${totalPages} (${meta.total})`}
          </span>
          <div className="flex items-center gap-1.5">
            <Button
              size="sm"
              variant="secondary"
              disabled={currentPage <= 1 || loading}
              onClick={() => onPageChange(currentPage - 1)}
            >
              <ChevronLeft className="h-3.5 w-3.5" aria-hidden="true" />
              {prevLabel}
            </Button>
            <Button
              size="sm"
              variant="secondary"
              disabled={currentPage >= totalPages || loading}
              onClick={() => onPageChange(currentPage + 1)}
            >
              {nextLabel}
              <ChevronRight className="h-3.5 w-3.5" aria-hidden="true" />
            </Button>
          </div>
        </div>
      ) : null}
    </div>
  );
}
