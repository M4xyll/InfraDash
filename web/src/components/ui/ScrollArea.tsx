import { ScrollArea as ScrollAreaPrimitive } from 'radix-ui'
import type { ComponentPropsWithRef } from 'react'

import { cn } from '@/lib/cn'

/** Scroll container with slim, theme-aware overlay scrollbars. */
export function ScrollArea({
  className,
  children,
  orientation = 'vertical',
  ...props
}: ComponentPropsWithRef<typeof ScrollAreaPrimitive.Root> & {
  orientation?: 'vertical' | 'horizontal' | 'both'
}) {
  return (
    <ScrollAreaPrimitive.Root className={cn('relative overflow-hidden', className)} {...props}>
      <ScrollAreaPrimitive.Viewport className="size-full rounded-[inherit] [&>div]:block!">
        {children}
      </ScrollAreaPrimitive.Viewport>
      {orientation !== 'horizontal' ? <Bar orientation="vertical" /> : null}
      {orientation !== 'vertical' ? <Bar orientation="horizontal" /> : null}
      <ScrollAreaPrimitive.Corner />
    </ScrollAreaPrimitive.Root>
  )
}

function Bar({ orientation }: { orientation: 'vertical' | 'horizontal' }) {
  return (
    <ScrollAreaPrimitive.Scrollbar
      orientation={orientation}
      className={cn(
        'flex touch-none p-0.5 transition-opacity duration-150 select-none',
        orientation === 'vertical' ? 'h-full w-2' : 'h-2 flex-col',
      )}
    >
      <ScrollAreaPrimitive.Thumb className="relative flex-1 rounded-full bg-line-strong hover:bg-fg-faint" />
    </ScrollAreaPrimitive.Scrollbar>
  )
}
