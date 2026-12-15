import { useId, useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import type { BandwidthPoint } from '@/api/types'
import { formatBitrate } from '@/lib/format'
import { useNow } from '@/lib/hooks/useNow'

import { chartMax, coveredSpan, frameEnd, seriesPaths } from '../lib/chartPaths'

const W = 1000
const H = 300
/**
 * A longer silence breaks the line so an outage shows as a gap, not as an
 * interpolated slope. Long enough to join the 30 s overview snapshots that
 * feed the chart while the socket is down.
 */
const GAP_MS = 45_000
/** Until this much of the window holds samples, say the chart is still filling in. */
const FILLING_MS = 60_000
const SERIES = [
  { key: 'rx_bps', color: 'var(--c-chart-1)', label: 'bandwidth.in' },
  { key: 'tx_bps', color: 'var(--c-chart-2)', label: 'bandwidth.out' },
] as const

export interface TrafficChartProps {
  points: readonly BandwidthPoint[]
  capacityBps: number | null
  windowMs: number
}

/**
 * Rolling traffic chart sliding with the clock: inbound and outbound areas,
 * the capacity as a dashed reference line when it is in view.
 */
export function TrafficChart({ points, capacityBps, windowMs }: TrafficChartProps) {
  const { t } = useTranslation('tv')
  const gradient = useId().replace(/:/g, '')
  const now = useNow(1_000)
  const max = useMemo(() => chartMax(points, capacityBps), [points, capacityBps])
  const to = frameEnd(points, now)
  const frame = { from: to - windowMs, to, max, width: W, height: H, gapMs: GAP_MS }
  const paths = SERIES.map((s) => ({ ...s, ...seriesPaths(points, s.key, frame) }))
  const capacityY = capacityBps && capacityBps <= max ? H * (1 - capacityBps / max) : null
  const minutes = Math.round(windowMs / 60_000)
  const filling = coveredSpan(points, frame.from, frame.to) < FILLING_MS
  const ticks = [minutes, (minutes * 2) / 3, minutes / 3, 0]

  return (
    <figure
      className="flex min-h-0 min-w-0 flex-1 flex-col gap-[0.7rem]"
      aria-label={t('bandwidth.chart', { minutes })}
    >
      <ul className="flex items-center gap-[1.4rem] text-[1rem] text-fg-muted">
        {SERIES.map((s) => (
          <li key={s.key} className="flex items-center gap-[0.5rem]">
            <span
              aria-hidden
              className="h-[0.2rem] w-[1.1rem] rounded-full"
              style={{ backgroundColor: s.color }}
            />
            {t(s.label)}
          </li>
        ))}
        {capacityY !== null ? (
          <li className="flex items-center gap-[0.5rem]">
            <span aria-hidden className="w-[1.1rem] border-t-2 border-dashed border-fg-subtle" />
            {t('bandwidth.capacityLine')}
          </li>
        ) : null}
      </ul>
      <div className="relative min-h-[8rem] flex-1">
        {[0, 0.5, 1].map((f) => (
          <div
            key={f}
            aria-hidden
            className="absolute inset-x-0 border-t border-chart-grid"
            style={{ top: `${(1 - f) * 100}%` }}
          >
            {f > 0 ? (
              <span className="absolute top-[0.2rem] left-0 numeric text-[0.9rem] text-fg-subtle">
                {formatBitrate(max * f, { decimals: 0 })}
              </span>
            ) : null}
          </div>
        ))}
        <svg
          viewBox={`0 0 ${W} ${H}`}
          preserveAspectRatio="none"
          aria-hidden
          className="absolute inset-0 size-full overflow-visible"
        >
          <defs>
            {paths.map((p) => (
              <linearGradient key={p.key} id={`${gradient}-${p.key}`} x1="0" x2="0" y1="0" y2="1">
                <stop offset="0%" stopColor={p.color} stopOpacity="0.24" />
                <stop offset="100%" stopColor={p.color} stopOpacity="0.02" />
              </linearGradient>
            ))}
          </defs>
          {paths.map((p) => (
            <path key={`${p.key}-area`} d={p.area} fill={`url(#${gradient}-${p.key})`} />
          ))}
          {capacityY !== null ? (
            <line
              x1="0"
              x2={W}
              y1={capacityY}
              y2={capacityY}
              stroke="var(--c-fg-subtle)"
              strokeDasharray="6 4"
              vectorEffect="non-scaling-stroke"
              style={{ strokeWidth: '0.12rem' }}
            />
          ) : null}
          {paths.map((p) => (
            <path
              key={`${p.key}-line`}
              d={p.line}
              fill="none"
              stroke={p.color}
              strokeLinejoin="round"
              strokeLinecap="round"
              vectorEffect="non-scaling-stroke"
              style={{ strokeWidth: '0.2rem' }}
            />
          ))}
        </svg>
        {paths.map((p) =>
          p.end ? (
            <span
              key={`${p.key}-end`}
              aria-hidden
              className="absolute size-[0.75rem] -translate-x-1/2 -translate-y-1/2 rounded-full ring-[0.2rem] ring-surface-1"
              style={{
                left: `${(p.end.x / W) * 100}%`,
                top: `${(p.end.y / H) * 100}%`,
                backgroundColor: p.color,
              }}
            />
          ) : null,
        )}
        {filling ? (
          <p className="absolute inset-0 grid place-items-center px-[2rem] text-center">
            <span className="rounded-full border border-line-subtle bg-surface-1 px-[1.1rem] py-[0.35rem] text-[1.15rem] text-fg-subtle">
              {t('bandwidth.filling', { count: minutes })}
            </span>
          </p>
        ) : null}
      </div>
      <div aria-hidden className="flex justify-between numeric text-[0.9rem] text-fg-subtle">
        {ticks.map((m) => (
          <span key={m}>
            {m === 0 ? t('bandwidth.now') : t('bandwidth.minutesAgo', { count: Math.round(m) })}
          </span>
        ))}
      </div>
    </figure>
  )
}
