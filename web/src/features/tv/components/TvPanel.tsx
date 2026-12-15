import type { ComponentPropsWithRef } from 'react'

import { cn } from '@/lib/cn'

/** Surface of the TV view: the app's panel, scaled up for viewing from across a room. */
export function TvPanel({ className, ...props }: ComponentPropsWithRef<'section'>) {
  return (
    <section
      className={cn(
        'relative flex min-h-0 min-w-0 flex-col overflow-hidden rounded-[1.1rem] border border-line bg-surface-1/85 p-[1.4rem] shadow-sm backdrop-blur-sm',
        className,
      )}
      {...props}
    />
  )
}

/** Small-caps heading of a TV panel. */
export function TvLabel({ className, children, ...props }: ComponentPropsWithRef<'h2'>) {
  return (
    <h2
      className={cn(
        'flex items-center gap-[0.6rem] text-[1rem] font-semibold tracking-[0.16em] text-fg-subtle uppercase [&_svg]:size-[1.15rem]',
        className,
      )}
      {...props}
    >
      {children}
    </h2>
  )
}
