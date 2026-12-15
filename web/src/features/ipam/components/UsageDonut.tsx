import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import type { SubnetUsage } from '@/api/types'
import { cn } from '@/lib/cn'
import { formatPercent } from '@/lib/format'

import { SEGMENT_STROKES } from '../lib/slotStyles'
import { usageSegments } from '../lib/usage'

export interface UsageDonutProps {
  usage: SubnetUsage
  /** Usable size of the subnet: the ring is drawn against it, like the percentage. */
  usable?: bigint | null
  size?: number
  className?: string
}

const RADIUS = 40
const CIRCUMFERENCE = 2 * Math.PI * RADIUS
/** Gap between segments, in percent of the ring. */
const GAP_PCT = 0.6

/** Ring of the used segments with the utilisation in the centre. */
export function UsageDonut({ usage, usable, size = 148, className }: UsageDonutProps) {
  const { t } = useTranslation('ipam')
  const segments = useMemo(() => usageSegments(usage, usable), [usage, usable])
  const arcs = useMemo(() => {
    const gap = segments.length > 1 ? GAP_PCT : 0
    return segments.map((s, i) => ({
      key: s.key,
      start: segments.slice(0, i).reduce((acc, prev) => acc + prev.displayPct, 0),
      length: Math.max(0.2, s.displayPct - gap),
    }))
  }, [segments])

  return (
    <div
      role="img"
      aria-label={t('detail.donutLabel', { pct: formatPercent(usage.utilization_pct) })}
      className={cn('relative grid shrink-0 place-items-center', className)}
      style={{ width: size, height: size }}
    >
      <svg viewBox="0 0 100 100" className="absolute inset-0 size-full -rotate-90">
        <circle
          cx="50"
          cy="50"
          r={RADIUS}
          fill="none"
          stroke="var(--c-surface-3)"
          strokeWidth="9"
        />
        {arcs.map((arc) => (
          <circle
            key={arc.key}
            cx="50"
            cy="50"
            r={RADIUS}
            fill="none"
            stroke={SEGMENT_STROKES[arc.key]}
            strokeWidth="9"
            strokeDasharray={`${(arc.length / 100) * CIRCUMFERENCE} ${CIRCUMFERENCE}`}
            strokeDashoffset={-(arc.start / 100) * CIRCUMFERENCE}
            className="transition-[stroke-dasharray,stroke-dashoffset] duration-700 ease-out motion-reduce:transition-none"
          />
        ))}
      </svg>
      <div className="relative flex flex-col items-center leading-tight">
        <span className="numeric text-2xl font-display text-fg">
          {formatPercent(usage.utilization_pct, { decimals: usage.utilization_pct < 10 ? 1 : 0 })}
        </span>
        <span className="text-2xs text-fg-subtle">{t('detail.utilised')}</span>
      </div>
    </div>
  )
}
