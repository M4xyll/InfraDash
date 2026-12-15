import type { ComponentPropsWithRef, ReactNode } from 'react'

import { cn } from '@/lib/cn'
import { TONE_CLASSES, type StatusTone } from '@/lib/status'

export type BadgeTone = StatusTone

export interface BadgeProps extends ComponentPropsWithRef<'span'> {
  tone?: BadgeTone
  /** soft: tinted background; outline: border only; solid: strong fill. */
  variant?: 'soft' | 'outline' | 'solid'
  size?: 'sm' | 'md'
  /** Leading coloured dot. */
  dot?: boolean
  icon?: ReactNode
  /** Monospace content (versions, IDs). */
  mono?: boolean
}

/** Compact label for states, kinds and counts. */
export function Badge({
  tone = 'neutral',
  variant = 'soft',
  size = 'sm',
  dot,
  icon,
  mono,
  className,
  children,
  ...props
}: BadgeProps) {
  const t = TONE_CLASSES[tone]
  return (
    <span
      className={cn(
        'inline-flex max-w-full shrink-0 items-center gap-1.5 rounded-sm border font-medium whitespace-nowrap',
        size === 'sm' ? 'h-5 px-1.5 text-2xs' : 'h-6 px-2 text-xs',
        variant === 'soft' && cn(t.soft, t.text, 'border-transparent'),
        variant === 'outline' && cn('bg-transparent', t.text, t.border),
        variant === 'solid' &&
          cn(
            tone === 'neutral' ? 'bg-surface-3 text-fg' : cn(t.solid, 'text-bg'),
            'border-transparent',
          ),
        mono && 'font-mono',
        className,
      )}
      {...props}
    >
      {dot ? <span aria-hidden className={cn('size-1.5 shrink-0 rounded-full', t.solid)} /> : null}
      {icon ? <span className="flex [&_svg]:size-3">{icon}</span> : null}
      <span className="truncate">{children}</span>
    </span>
  )
}
