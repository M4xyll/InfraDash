import type { ReactNode } from 'react'

import { cn } from '@/lib/cn'

/** Titled group of form fields inside the monitor sheet. */
export function FormSection({
  title,
  description,
  children,
  className,
}: {
  title: string
  description?: ReactNode
  children: ReactNode
  className?: string
}) {
  return (
    <fieldset className={cn('flex min-w-0 flex-col gap-4', className)}>
      <legend className="mb-3 flex w-full flex-col gap-0.5 border-b border-line-subtle pb-2">
        <span className="text-xs font-semibold tracking-wide text-fg-muted uppercase">{title}</span>
        {description ? <span className="text-xs text-fg-subtle">{description}</span> : null}
      </legend>
      {children}
    </fieldset>
  )
}
