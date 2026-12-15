import type { ReactNode } from 'react'

import { cn } from '@/lib/cn'

/** A style guide section with an anchor. */
export function Section({
  id,
  title,
  description,
  children,
}: {
  id: string
  title: string
  description?: string
  children: ReactNode
}) {
  return (
    <section
      id={id}
      className="scroll-mt-20 border-t border-line-subtle pt-10 pb-4 first:border-t-0 first:pt-0"
    >
      <header className="mb-6 flex flex-col gap-1">
        <h2 className="text-xl font-display text-fg">{title}</h2>
        {description ? <p className="max-w-2xl text-sm text-fg-subtle">{description}</p> : null}
      </header>
      <div className="flex flex-col gap-8">{children}</div>
    </section>
  )
}

/** A labelled specimen inside a section. */
export function Specimen({
  title,
  children,
  className,
}: {
  title: string
  children: ReactNode
  className?: string
}) {
  return (
    <div className="flex flex-col gap-3">
      <h3 className="text-xs font-medium text-fg-subtle">{title}</h3>
      <div className={cn('rounded-xl border border-line bg-surface-1 p-5', className)}>
        {children}
      </div>
    </div>
  )
}
