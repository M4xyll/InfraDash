import type { ReactNode } from 'react'

import { cn } from '@/lib/cn'

export interface SectionHeaderProps {
  title: ReactNode
  description?: ReactNode
  actions?: ReactNode
  /** Heading level (default h2). */
  as?: 'h2' | 'h3'
  className?: string
}

/** Heading of a section inside a page. */
export function SectionHeader({
  title,
  description,
  actions,
  as: Heading = 'h2',
  className,
}: SectionHeaderProps) {
  return (
    <div className={cn('flex items-end justify-between gap-3 pb-3', className)}>
      <div className="min-w-0">
        <Heading className="text-md font-semibold text-fg">{title}</Heading>
        {description ? <p className="mt-0.5 text-sm text-fg-subtle">{description}</p> : null}
      </div>
      {actions ? <div className="flex shrink-0 items-center gap-2">{actions}</div> : null}
    </div>
  )
}
