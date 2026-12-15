import { ArrowRight } from 'lucide-react'
import type { ReactNode } from 'react'
import { Link } from 'react-router'

/** Quiet "see more" link in a card header. Renders nothing without a target. */
export function PanelLink({ to, children }: { to: string | undefined; children: ReactNode }) {
  if (!to) return null
  return (
    <Link
      to={to}
      className="group inline-flex items-center gap-1 rounded-xs text-xs font-medium text-fg-subtle transition-colors hover:text-accent-ink"
    >
      {children}
      <ArrowRight
        aria-hidden
        className="size-3.5 transition-transform duration-150 group-hover:translate-x-0.5 motion-reduce:transition-none"
      />
    </Link>
  )
}
