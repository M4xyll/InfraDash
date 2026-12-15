import type { ReactNode } from 'react'
import { Link } from 'react-router'

/** Titled block of the capacity card; the title links to the owning page when permitted. */
export function CapacitySection({
  icon,
  title,
  to,
  meta,
  children,
}: {
  icon: ReactNode
  title: string
  to: string | undefined
  meta?: ReactNode
  children: ReactNode
}) {
  return (
    <section className="flex flex-col gap-2.5">
      <div className="flex items-center justify-between gap-3">
        <h4 className="flex items-center gap-2 text-sm font-medium text-fg [&_svg]:size-4 [&_svg]:text-fg-subtle">
          {icon}
          {to ? (
            <Link to={to} className="rounded-xs transition-colors hover:text-accent-ink">
              {title}
            </Link>
          ) : (
            title
          )}
        </h4>
        {meta ? (
          <div className="flex shrink-0 items-center gap-2 text-xs text-fg-subtle">{meta}</div>
        ) : null}
      </div>
      {children}
    </section>
  )
}
