import type { ReactNode } from 'react'

import { cn } from '@/lib/cn'

/** Titled group of fields inside a form sheet. */
export function FormSection({
  title,
  description,
  children,
  className,
}: {
  title: ReactNode
  description?: ReactNode
  children: ReactNode
  className?: string
}) {
  return (
    <section className={cn('flex flex-col gap-3', className)}>
      <header className="flex flex-col gap-0.5 border-b border-line-subtle pb-2">
        <h3 className="text-xs font-semibold tracking-wide text-fg-muted uppercase">{title}</h3>
        {description ? <p className="text-xs text-fg-subtle">{description}</p> : null}
      </header>
      <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">{children}</div>
    </section>
  )
}
