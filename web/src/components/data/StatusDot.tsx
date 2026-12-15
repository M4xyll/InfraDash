import { cn } from '@/lib/cn'
import { statusTone, TONE_CLASSES, type StatusKind, type StatusTone } from '@/lib/status'

export interface StatusDotProps {
  /** Status value; its tone is resolved from `kind`. */
  status?: string
  kind?: StatusKind
  /** Explicit tone (overrides status/kind). */
  tone?: StatusTone
  size?: 'sm' | 'md' | 'lg'
  /** Pulse ring; defaults to true for the "down" tone. */
  pulse?: boolean
  className?: string
}

const sizes = { sm: 'size-1.5', md: 'size-2', lg: 'size-2.5' }

/**
 * Status mark. Each tone also has its own shape so status never relies on
 * colour alone: up ●, down ● with a breathing ring, degraded ◆,
 * unknown ○, maintenance ■. Decorative: pair it with a text label.
 */
export function StatusDot({
  status,
  kind = 'asset',
  tone,
  size = 'md',
  pulse,
  className,
}: StatusDotProps) {
  const resolved = tone ?? statusTone(kind, status ?? 'unknown')
  const t = TONE_CLASSES[resolved]
  const shouldPulse = pulse ?? resolved === 'down'
  const shape =
    resolved === 'degraded'
      ? 'rotate-45 rounded-[1px] scale-90'
      : resolved === 'maintenance'
        ? 'rounded-[2px] scale-90'
        : 'rounded-full'
  return (
    <span aria-hidden className={cn('relative inline-flex shrink-0', sizes[size], className)}>
      {shouldPulse ? (
        <span
          className={cn(
            'absolute inset-0 animate-pulse-ring rounded-full motion-reduce:hidden',
            t.solid,
          )}
        />
      ) : null}
      <span
        className={cn(
          'relative inline-flex size-full',
          shape,
          resolved === 'unknown' ? 'border-[1.5px] border-unknown-solid bg-transparent' : t.solid,
        )}
      />
    </span>
  )
}
