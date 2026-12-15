import { Separator as SeparatorPrimitive } from 'radix-ui'
import type { ComponentPropsWithRef } from 'react'

import { cn } from '@/lib/cn'

/** 1px rule. Decorative by default (not announced). */
export function Separator({
  className,
  orientation = 'horizontal',
  decorative = true,
  ...props
}: ComponentPropsWithRef<typeof SeparatorPrimitive.Root>) {
  return (
    <SeparatorPrimitive.Root
      orientation={orientation}
      decorative={decorative}
      className={cn(
        'shrink-0 bg-line-subtle',
        orientation === 'horizontal' ? 'h-px w-full' : 'h-full w-px',
        className,
      )}
      {...props}
    />
  )
}
