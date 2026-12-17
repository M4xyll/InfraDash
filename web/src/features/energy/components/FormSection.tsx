import type { ReactNode } from 'react'

/** Titled group of fields inside a long form (keeps sheets scannable). */
export function FormSection({
  title,
  description,
  children,
}: {
  title: ReactNode
  description?: ReactNode
  children: ReactNode
}) {
  return (
    <fieldset className="flex min-w-0 flex-col gap-4">
      <legend className="mb-3 flex w-full items-center gap-3 text-2xs font-semibold tracking-wider text-fg-subtle uppercase">
        {title}
        <span aria-hidden className="h-px flex-1 bg-line-subtle" />
      </legend>
      {description ? <p className="-mt-2 text-xs text-fg-subtle">{description}</p> : null}
      {children}
    </fieldset>
  )
}
