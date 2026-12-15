import { ArrowDownLeft, ArrowUpRight } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Gauge } from '@/components/data/Gauge'
import { Bitrate } from '@/components/data/Units'
import { Skeleton } from '@/components/ui/Skeleton'
import { formatMbps, formatPercent } from '@/lib/format'

import { directionPct } from '../lib/rates'

export interface DirectionGaugeProps {
  direction: 'rx' | 'tx'
  bps: number | null | undefined
  capacityMbps: number | null | undefined
  warnAt: number
  loading?: boolean
}

/** Radial share of the capacity used by one direction, with the rate in full. */
export function DirectionGauge({
  direction,
  bps,
  capacityMbps,
  warnAt,
  loading,
}: DirectionGaugeProps) {
  const { t } = useTranslation('bandwidth')
  const pct = directionPct(bps, capacityMbps)
  const label = t(direction === 'rx' ? 'live.inbound' : 'live.outbound')
  const Icon = direction === 'rx' ? ArrowDownLeft : ArrowUpRight
  return (
    <div className="flex min-w-0 items-center gap-4">
      {loading ? (
        <Skeleton className="size-[104px] shrink-0 rounded-full" />
      ) : (
        <Gauge
          value={pct}
          size={104}
          warnAt={warnAt}
          critAt={Math.max(warnAt, 95)}
          label={t('live.ofCapacity')}
          display={formatPercent(pct, { decimals: 0 })}
          className="shrink-0"
        />
      )}
      <div className="flex min-w-0 flex-col gap-1">
        <span className="flex items-center gap-1 text-xs font-medium text-fg-subtle">
          <Icon
            className="size-3.5"
            aria-hidden
            style={{ color: direction === 'rx' ? 'var(--c-chart-1)' : 'var(--c-chart-2)' }}
          />
          {label}
        </span>
        {loading ? (
          <Skeleton className="h-8 w-28" />
        ) : (
          <Bitrate bps={bps} className="text-[1.9rem] leading-none font-display text-fg" />
        )}
        <span className="truncate text-xs text-fg-subtle">
          {capacityMbps && capacityMbps > 0
            ? t('live.capacityOf', { capacity: formatMbps(capacityMbps) })
            : t('live.noCapacity')}
        </span>
      </div>
    </div>
  )
}
