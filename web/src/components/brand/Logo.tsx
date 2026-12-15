import { cn } from '@/lib/cn'

import { LogoMark } from './LogoMark'

export interface LogoProps {
  /** Mark size in px (the wordmark scales with it). */
  size?: number
  /** Hide the wordmark (collapsed sidebar). */
  markOnly?: boolean
  className?: string
}

/** Mark + "InfraDash" wordmark. */
export function Logo({ size = 24, markOnly, className }: LogoProps) {
  return (
    <span className={cn('inline-flex items-center gap-2.5 text-fg', className)}>
      <LogoMark size={size} title={markOnly ? 'InfraDash' : undefined} />
      {markOnly ? null : (
        <span
          className="leading-none font-display tracking-[-0.03em] whitespace-nowrap"
          style={{ fontSize: Math.round(size * 0.72) }}
        >
          InfraDash
        </span>
      )}
    </span>
  )
}
