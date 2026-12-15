import { ArrowDown, ArrowUp } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { capacityPct } from '@/features/dashboard/lib/capacity'
import { cn } from '@/lib/cn'
import { bitrateParts, EMPTY_VALUE, formatMbps, formatPercent } from '@/lib/format'
import { usageTone, type StatusTone } from '@/lib/status'

const STROKES: Partial<Record<StatusTone, string>> = {
  accent: 'var(--c-accent)',
  degraded: 'var(--c-degraded-solid)',
  down: 'var(--c-down-solid)',
}

export interface TvGaugeProps {
  direction: 'in' | 'out'
  bps: number | null | undefined
  capacityMbps: number | null | undefined
  warnAt: number
}

/** 240° gauge of one traffic direction against the fleet capacity. */
export function TvGauge({ direction, bps, capacityMbps, warnAt }: TvGaugeProps) {
  const { t } = useTranslation('tv')
  const pct = capacityPct(bps, capacityMbps)
  const tone = pct === null ? 'neutral' : usageTone(pct, warnAt)
  const r = 42
  const circumference = 2 * Math.PI * r
  const track = circumference * (240 / 360)
  const fill = pct === null ? 0 : (track * Math.min(100, pct)) / 100
  const parts = bitrateParts(bps)
  const Arrow = direction === 'in' ? ArrowDown : ArrowUp
  const label = t(`bandwidth.${direction}`)

  return (
    <div className="flex flex-col items-center gap-[0.6rem]">
      <div
        role="meter"
        aria-label={label}
        aria-valuemin={0}
        aria-valuemax={100}
        aria-valuenow={pct === null ? undefined : Math.round(pct)}
        className="relative grid size-[14.5rem] place-items-center"
      >
        <svg
          viewBox="0 0 100 100"
          aria-hidden
          className="absolute inset-0 size-full rotate-[150deg]"
        >
          <circle
            cx="50"
            cy="50"
            r={r}
            fill="none"
            stroke="var(--c-line)"
            strokeWidth="6"
            strokeLinecap="round"
            strokeDasharray={`${track} ${circumference}`}
          />
          <circle
            cx="50"
            cy="50"
            r={r}
            fill="none"
            stroke={STROKES[tone] ?? 'transparent'}
            strokeWidth="6"
            strokeLinecap="round"
            strokeDasharray={`${fill} ${circumference}`}
            className="transition-[stroke-dasharray] duration-1000 ease-out"
          />
        </svg>
        <div className="relative flex flex-col items-center leading-none">
          <span className="numeric text-[3rem] font-display text-fg">
            {parts?.value ?? EMPTY_VALUE}
          </span>
          <span className="mt-[0.3rem] text-[1.2rem] text-fg-subtle">{parts?.unit}</span>
        </div>
        <span
          className={cn(
            'absolute bottom-[0.6rem] numeric text-[1.05rem] font-semibold',
            tone === 'down' ? 'text-down' : tone === 'degraded' ? 'text-degraded' : 'text-fg-muted',
          )}
        >
          {pct === null ? EMPTY_VALUE : formatPercent(pct, { decimals: 0 })}
        </span>
      </div>
      <div className="flex flex-col items-center gap-[0.15rem]">
        <span className="flex items-center gap-[0.4rem] text-[1.05rem] font-semibold tracking-[0.16em] text-fg-muted uppercase">
          <Arrow
            aria-hidden
            className={cn('size-[1.1rem]', direction === 'in' ? 'text-chart-1' : 'text-chart-2')}
          />
          {label}
        </span>
        <span className="text-[0.95rem] text-fg-subtle">
          {capacityMbps && capacityMbps > 0
            ? t('bandwidth.ofCapacity', { capacity: formatMbps(capacityMbps) })
            : t('bandwidth.noCapacity')}
        </span>
      </div>
    </div>
  )
}
