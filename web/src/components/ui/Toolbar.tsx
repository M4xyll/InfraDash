import type { ComponentPropsWithRef } from 'react'

import { cn } from '@/lib/cn'

/** Row of filters and actions above a table or chart. Wraps on small screens. */
export function Toolbar({ className, ...props }: ComponentPropsWithRef<'div'>) {
  return (
    <div
      role="toolbar"
      className={cn('flex flex-wrap items-center gap-2 pb-3', className)}
      {...props}
    />
  )
}

/** Groups related toolbar controls. */
export function ToolbarGroup({ className, ...props }: ComponentPropsWithRef<'div'>) {
  return <div className={cn('flex flex-wrap items-center gap-2', className)} {...props} />
}

/** Pushes the following items to the right. */
export function ToolbarSpacer() {
  return <div aria-hidden className="flex-1" />
}
