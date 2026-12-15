import type { ComponentPropsWithRef } from 'react'

import { cn } from '@/lib/cn'

/** Keyboard key cap. */
export function Kbd({ className, ...props }: ComponentPropsWithRef<'kbd'>) {
  return (
    <kbd
      className={cn(
        'inline-flex h-5 min-w-5 items-center justify-center rounded-xs border border-b-2 border-line bg-surface-2 px-1 font-sans text-2xs font-medium text-fg-subtle',
        className,
      )}
      {...props}
    />
  )
}
