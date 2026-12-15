import type { ReactNode } from 'react'

import { cn } from '@/lib/cn'

export interface EmptyStateProps {
  icon?: ReactNode
  title: ReactNode
  description?: ReactNode
  /** Primary next step (e.g. "Add server"). */
  action?: ReactNode
  /** Secondary link (docs, clear filters). */
  secondaryAction?: ReactNode
  /** compact: inside cards/tables; default: page-level. */
  size?: 'compact' | 'default'
  className?: string
}

/**
 * Empty state: says what is missing and offers the next step. Reads as an
 * invitation to act, never as an apology.
 */
export function EmptyState({
  icon,
  title,
  description,
  action,
  secondaryAction,
  size = 'default',
  className,
}: EmptyStateProps) {
  return (
    <div
      className={cn(
        'flex flex-col items-center justify-center text-center',
        size === 'compact' ? 'gap-2 px-4 py-8' : 'gap-3 px-6 py-16',
        className,
      )}
    >
      {icon ? (
        <div className="relative mb-1 grid size-12 place-items-center rounded-lg border border-line bg-surface-2 text-fg-subtle shadow-highlight [&_svg]:size-5">
          {/* Registration marks: a nod to the graticule. */}
          <span
            aria-hidden
            className="absolute -top-1 -left-1 size-2 border-t border-l border-line-strong"
          />
          <span
            aria-hidden
            className="absolute -right-1 -bottom-1 size-2 border-r border-b border-line-strong"
          />
          {icon}
        </div>
      ) : null}
      <div className="flex max-w-sm flex-col gap-1">
        <h3 className={cn('font-semibold text-fg', size === 'compact' ? 'text-sm' : 'text-md')}>
          {title}
        </h3>
        {description ? <p className="text-sm text-fg-subtle">{description}</p> : null}
      </div>
      {action || secondaryAction ? (
        <div className="mt-1 flex flex-wrap items-center justify-center gap-2">
          {action}
          {secondaryAction}
        </div>
      ) : null}
    </div>
  )
}
