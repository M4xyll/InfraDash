import type { ComponentPropsWithRef } from 'react'

import { cn } from '@/lib/cn'

/** Loading placeholder with a soft shimmer. Size it like the content it replaces. */
export function Skeleton({ className, ...props }: ComponentPropsWithRef<'div'>) {
  return <div aria-hidden className={cn('skeleton rounded-sm', className)} {...props} />
}

/** A few text lines of decreasing width. */
export function SkeletonText({ lines = 3, className }: { lines?: number; className?: string }) {
  return (
    <div aria-hidden className={cn('flex flex-col gap-2', className)}>
      {Array.from({ length: lines }, (_, i) => (
        <Skeleton key={i} className="h-3" style={{ width: `${100 - i * 14}%` }} />
      ))}
    </div>
  )
}
