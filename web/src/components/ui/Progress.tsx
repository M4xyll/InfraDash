import { Progress as ProgressPrimitive } from 'radix-ui'

import { cn } from '@/lib/cn'
import { TONE_CLASSES, type StatusTone } from '@/lib/status'

export interface ProgressProps {
  /** 0..100; null = indeterminate. */
  value: number | null
  tone?: StatusTone
  size?: 'xs' | 'sm' | 'md'
  className?: string
  'aria-label'?: string
}

/** Thin linear progress bar. For capacity, prefer UsageBar. */
export function Progress({
  value,
  tone = 'accent',
  size = 'sm',
  className,
  ...props
}: ProgressProps) {
  const clamped = value === null ? null : Math.max(0, Math.min(100, value))
  return (
    <ProgressPrimitive.Root
      value={clamped}
      max={100}
      aria-label={props['aria-label']}
      className={cn(
        'relative w-full overflow-hidden rounded-full bg-surface-3',
        size === 'xs' ? 'h-1' : size === 'sm' ? 'h-1.5' : 'h-2',
        className,
      )}
    >
      <ProgressPrimitive.Indicator
        className={cn(
          'h-full rounded-full transition-[width] duration-500 ease-out',
          TONE_CLASSES[tone].solid,
          clamped === null && 'w-1/3 animate-[shimmer_1.4s_linear_infinite]',
        )}
        style={clamped === null ? undefined : { width: `${clamped}%` }}
      />
    </ProgressPrimitive.Root>
  )
}
