import type { ReactNode } from 'react'

import { cn } from '@/lib/cn'
import { EMPTY_VALUE, formatPercent } from '@/lib/format'
import { TONE_CLASSES, usageTone } from '@/lib/status'

import { TvLabel, TvPanel } from './TvPanel'

export interface TvMeterProps {
  icon: ReactNode
  label: string
  /** 0..100, null when there is nothing to measure. */
  pct: number | null
  /** "1.2 TiB of 4 TiB", or why there is no figure. */
  detail: string
  warnAt: number
  /** Extra warning shown under the bar (failed backups...). */
  alert?: string | null
}

/** Usage meter for the wall: big percentage, thick bar, plain-words detail. */
export function TvMeter({ icon, label, pct, detail, warnAt, alert }: TvMeterProps) {
  const tone = pct === null ? 'neutral' : usageTone(pct, warnAt)
  return (
    <TvPanel className="gap-[0.7rem]">
      <div className="flex items-baseline justify-between gap-[1rem]">
        <TvLabel>
          {icon}
          {label}
        </TvLabel>
        <span
          className={cn(
            'numeric text-[2.3rem] leading-none font-display',
            tone === 'down' ? 'text-down' : tone === 'degraded' ? 'text-degraded' : 'text-fg',
          )}
        >
          {pct === null ? EMPTY_VALUE : formatPercent(pct, { decimals: 0 })}
        </span>
      </div>
      <div
        role="meter"
        aria-label={label}
        aria-valuemin={0}
        aria-valuemax={100}
        aria-valuenow={pct === null ? undefined : Math.round(pct)}
        className="h-[0.7rem] overflow-hidden rounded-full bg-surface-3"
      >
        <div
          className={cn(
            'h-full rounded-full transition-[width] duration-1000 ease-out',
            TONE_CLASSES[tone].solid,
          )}
          style={{ width: `${Math.max(0, Math.min(100, pct ?? 0))}%` }}
        />
      </div>
      <p className="flex items-center justify-between gap-[1rem] text-[1.05rem]">
        <span className="truncate text-fg-subtle">{detail}</span>
        {alert ? <span className="shrink-0 font-semibold text-down">{alert}</span> : null}
      </p>
    </TvPanel>
  )
}
