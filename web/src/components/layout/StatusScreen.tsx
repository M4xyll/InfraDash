import type { ReactNode } from 'react'

import { Logo } from '@/components/brand/Logo'
import { cn } from '@/lib/cn'

export interface StatusScreenProps {
  /** Large mono code ("404", "403"...). */
  code?: string
  icon?: ReactNode
  title: ReactNode
  description?: ReactNode
  actions?: ReactNode
  /** Fill the viewport (outside the app shell). */
  fullScreen?: boolean
  className?: string
}

/** Page-level state: not found, forbidden, crashed, unreachable. */
export function StatusScreen({
  code,
  icon,
  title,
  description,
  actions,
  fullScreen,
  className,
}: StatusScreenProps) {
  return (
    <div
      className={cn(
        'relative isolate flex flex-col items-center justify-center px-6 text-center',
        fullScreen ? 'min-h-dvh bg-bg' : 'min-h-[60vh] py-16',
        className,
      )}
    >
      {fullScreen ? (
        <>
          <div
            aria-hidden
            className="absolute inset-0 -z-10 bg-graticule mask-fade-radial opacity-60"
          />
          {/* Outside the shell the brand anchors the page, matching the sign-in header. */}
          <div className="absolute top-0 left-0 flex h-16 items-center px-5 sm:px-8">
            <Logo />
          </div>
        </>
      ) : null}
      {icon ? (
        <div className="mb-5 grid size-12 place-items-center rounded-xl border border-line bg-surface-1 text-fg-subtle shadow-sm [&_svg]:size-5">
          {icon}
        </div>
      ) : null}
      {code ? <p className="mb-2 font-mono numeric text-sm text-fg-faint">{code}</p> : null}
      <h1 className="max-w-lg text-2xl font-display text-fg">{title}</h1>
      {description ? <p className="mt-2 max-w-md text-base text-fg-subtle">{description}</p> : null}
      {actions ? (
        <div className="mt-6 flex flex-wrap items-center justify-center gap-2">{actions}</div>
      ) : null}
    </div>
  )
}
