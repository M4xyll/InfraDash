import type { ReactNode } from 'react'

import { cn } from '@/lib/cn'

export interface SetupStepProps {
  /** Position in the procedure (1-based). */
  index: number
  title: ReactNode
  /** id of the title, for controls labelled by the step. */
  titleId?: string
  children?: ReactNode
  className?: string
}

/** One numbered step of the enrolment procedure. */
export function SetupStep({ index, title, titleId, children, className }: SetupStepProps) {
  return (
    <li className={cn('grid grid-cols-[1.5rem_minmax(0,1fr)] gap-x-3 gap-y-1.5', className)}>
      <span
        aria-hidden
        className="grid size-6 place-items-center rounded-full border border-line bg-surface-2 font-mono text-2xs font-medium text-fg-muted"
      >
        {index}
      </span>
      <p id={titleId} className="self-center text-sm font-medium text-fg">
        {title}
      </p>
      {children ? <div className="col-start-2 flex min-w-0 flex-col gap-2">{children}</div> : null}
    </li>
  )
}
