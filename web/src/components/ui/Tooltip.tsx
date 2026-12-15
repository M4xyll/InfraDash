import { Tooltip as TooltipPrimitive } from 'radix-ui'
import type { ReactElement, ReactNode } from 'react'

import { cn } from '@/lib/cn'

/** Mounted once in app/providers.tsx. */
export const TooltipProvider = TooltipPrimitive.Provider

export interface TooltipProps {
  content: ReactNode
  children: ReactElement
  side?: 'top' | 'right' | 'bottom' | 'left'
  align?: 'start' | 'center' | 'end'
  /** Keyboard shortcut shown after the content. */
  shortcut?: ReactNode
  delayDuration?: number
  disabled?: boolean
  className?: string
}

/** Short, non-essential hint on hover/focus. Never put required info only here. */
export function Tooltip({
  content,
  children,
  side = 'top',
  align = 'center',
  shortcut,
  delayDuration,
  disabled,
  className,
}: TooltipProps) {
  if (disabled || content === null || content === undefined || content === '') return children
  return (
    <TooltipPrimitive.Root delayDuration={delayDuration}>
      <TooltipPrimitive.Trigger asChild>{children}</TooltipPrimitive.Trigger>
      <TooltipPrimitive.Portal>
        <TooltipPrimitive.Content
          side={side}
          align={align}
          sideOffset={6}
          collisionPadding={8}
          className={cn(
            'z-tooltip flex max-w-xs items-center gap-2 rounded-sm border border-line bg-surface-3 px-2 py-1 text-xs text-fg shadow-md',
            'origin-(--radix-tooltip-content-transform-origin) data-[state=closed]:animate-fade-out data-[state=delayed-open]:animate-pop-in data-[state=instant-open]:animate-fade-in',
            className,
          )}
        >
          {content}
          {shortcut ? <span className="text-fg-subtle">{shortcut}</span> : null}
        </TooltipPrimitive.Content>
      </TooltipPrimitive.Portal>
    </TooltipPrimitive.Root>
  )
}
