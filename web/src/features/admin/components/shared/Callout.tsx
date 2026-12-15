import { Info, TriangleAlert } from 'lucide-react'
import type { ReactNode } from 'react'

import { cn } from '@/lib/cn'

export interface CalloutProps {
  tone?: 'info' | 'warning'
  title?: ReactNode
  children?: ReactNode
  /** Replaces the default icon. */
  icon?: ReactNode
  className?: string
}

/** Short explanatory note inside forms and cards (not for errors: use GuardCallout). */
export function Callout({ tone = 'info', title, children, icon, className }: CalloutProps) {
  return (
    <div
      className={cn(
        'flex items-start gap-2.5 rounded-md border px-3 py-2.5 text-sm',
        tone === 'warning'
          ? 'border-degraded/30 bg-degraded-soft text-fg'
          : 'border-line bg-surface-2/60 text-fg-muted',
        className,
      )}
    >
      <span
        className={cn(
          'mt-0.5 flex shrink-0 [&_svg]:size-4',
          tone === 'warning' ? 'text-degraded' : 'text-fg-subtle',
        )}
        aria-hidden
      >
        {icon ?? (tone === 'warning' ? <TriangleAlert /> : <Info />)}
      </span>
      <div className="flex min-w-0 flex-col gap-0.5">
        {title ? <p className="font-medium text-fg">{title}</p> : null}
        {children ? <div className="text-fg-muted">{children}</div> : null}
      </div>
    </div>
  )
}
