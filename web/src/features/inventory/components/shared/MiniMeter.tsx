import { cn } from '@/lib/cn'
import { formatPercent } from '@/lib/format'
import { TONE_CLASSES, usageTone } from '@/lib/status'

export interface MiniMeterProps {
  /** Short visible label ("CPU", "RAM"). */
  label: string
  /** 0..100, null = no data. */
  value: number | null
  /** Accessible name of the meter ("CPU usage"). */
  ariaLabel: string
  className?: string
}

/** One-line usage bar for dense table cells and cards. */
export function MiniMeter({ label, value, ariaLabel, className }: MiniMeterProps) {
  const tone = usageTone(value)
  const pct = value === null ? 0 : Math.max(0, Math.min(100, value))
  return (
    <div className={cn('flex min-w-0 items-center gap-2', className)}>
      <span className="w-7 shrink-0 text-2xs font-medium text-fg-subtle">{label}</span>
      <div
        role="meter"
        aria-label={ariaLabel}
        aria-valuemin={0}
        aria-valuemax={100}
        aria-valuenow={value === null ? undefined : Math.round(value)}
        className="relative h-1.5 min-w-8 flex-1 overflow-hidden rounded-full bg-surface-3"
      >
        <div
          className={cn(
            'h-full rounded-full transition-[width] duration-500 ease-out motion-reduce:transition-none',
            TONE_CLASSES[tone].solid,
          )}
          style={{ width: `${pct}%` }}
        />
      </div>
      <span
        className={cn(
          'w-9 shrink-0 text-right numeric text-2xs',
          value === null ? 'text-fg-faint' : 'text-fg-muted',
        )}
      >
        {formatPercent(value, { decimals: 0 })}
      </span>
    </div>
  )
}
