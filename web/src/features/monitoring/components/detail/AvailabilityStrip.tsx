import { memo, useState, type KeyboardEvent } from 'react'
import { useTranslation } from 'react-i18next'

import { StatusDot } from '@/components/data/StatusDot'
import { cn } from '@/lib/cn'
import { formatDateTime, formatNumber, formatPercent, formatTime } from '@/lib/format'

import type { AvailabilityBucket, BucketState } from '../../lib/availability'

const BAR_CLASSES: Record<BucketState, string> = {
  up: 'bg-up-solid',
  down: 'bg-down-solid',
  empty: 'bg-surface-3',
}

export interface AvailabilityStripProps {
  buckets: readonly AvailabilityBucket[]
  /** Accessible summary of the whole strip. */
  label: string
}

/**
 * Status-page style strip: one bar per time bucket. Hover or focus the strip
 * and use the arrow keys to read a bar's details in the line below.
 */
export function AvailabilityStrip({ buckets, label }: AvailabilityStripProps) {
  const { t } = useTranslation('monitoring')
  const [active, setActive] = useState<number | null>(null)
  const current = active === null ? null : (buckets[active] ?? null)

  const onKeyDown = (e: KeyboardEvent<HTMLDivElement>) => {
    const last = buckets.length - 1
    const moves: Record<string, number> = {
      ArrowLeft: Math.max(0, (active ?? last + 1) - 1),
      ArrowRight: Math.min(last, (active ?? -1) + 1),
      Home: 0,
      End: last,
    }
    const next = moves[e.key]
    if (next === undefined) return
    e.preventDefault()
    setActive(next)
  }

  const detail = current
    ? `${formatDateTime(current.start)} – ${formatTime(current.end)} · ${
        current.total === 0
          ? t('availability.noData')
          : t('availability.bucket', {
              count: current.total,
              total: formatNumber(current.total),
              failed: formatNumber(current.failed),
              uptime: formatPercent(current.uptimePct, { decimals: 1 }),
            })
      }`
    : null

  // A slider: arrow keys move through the periods, the value text reads the hovered one.
  return (
    <div className="flex flex-col gap-2">
      <div
        role="slider"
        aria-label={label}
        aria-valuemin={0}
        aria-valuemax={Math.max(0, buckets.length - 1)}
        aria-valuenow={active ?? Math.max(0, buckets.length - 1)}
        aria-valuetext={detail ?? label}
        tabIndex={0}
        onKeyDown={onKeyDown}
        onBlur={() => setActive(null)}
        onMouseLeave={() => setActive(null)}
        className="flex h-9 items-stretch gap-px rounded-sm sm:gap-[2px]"
      >
        <Bars buckets={buckets} active={active} onHover={setActive} />
      </div>
      <div className="flex min-h-5 items-center justify-between gap-3 text-xs text-fg-subtle">
        {current ? (
          <p className="flex min-w-0 items-center gap-1.5 text-fg-muted">
            <StatusDot
              tone={current.state === 'up' ? 'up' : current.state === 'down' ? 'down' : 'unknown'}
              size="sm"
              pulse={false}
            />
            <span className="truncate numeric">{detail}</span>
          </p>
        ) : (
          <>
            <span className="numeric">{formatDateTime(buckets[0]?.start)}</span>
            <span>{t('availability.now')}</span>
          </>
        )}
      </div>
    </div>
  )
}

/** The bars only re-render when the data or the highlighted bar changes. */
const Bars = memo(function Bars({
  buckets,
  active,
  onHover,
}: {
  buckets: readonly AvailabilityBucket[]
  active: number | null
  onHover: (index: number) => void
}) {
  return buckets.map((b, i) => (
    <span
      key={b.start}
      aria-hidden
      onMouseEnter={() => onHover(i)}
      className={cn(
        'min-w-0 flex-1 rounded-[2px] transition-opacity duration-100 motion-reduce:transition-none',
        BAR_CLASSES[b.state],
        active !== null && active !== i && 'opacity-45',
        active === i && 'ring-2 ring-fg/40 ring-offset-1 ring-offset-surface-1',
      )}
    />
  ))
})
