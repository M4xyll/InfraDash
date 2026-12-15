import { Activity } from 'lucide-react'
import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import type { Overview } from '@/api/types'
import { Sparkline } from '@/components/data/Sparkline'
import { StatTile } from '@/components/data/StatTile'
import { formatMbps, formatPercent } from '@/lib/format'

import { totalsSince } from '../lib/bandwidthBuffer'
import { capacityPct, thresholdTone } from '../lib/capacity'
import { useBandwidthStream } from '../hooks/useBandwidthStream'
import { useLiveBandwidth } from '../hooks/useLiveBandwidth'
import { STREAM_WINDOW_MS, useLiveBandwidthSeries } from '../hooks/useLiveBandwidthSeries'
import { LiveRates } from './LiveRates'

const TREND_SPAN_MS = 15 * 60_000

export interface BandwidthTileProps {
  overview: Overview | undefined
  warnPct: number
  to?: string
  className?: string
}

/** Live fleet in/out rates against capacity, with a 15-minute trend. */
export function BandwidthTile({ overview, warnPct, to, className }: BandwidthTileProps) {
  const { t } = useTranslation('dashboard')
  const live = useLiveBandwidth(overview)
  const samples = useBandwidthStream(STREAM_WINDOW_MS, live)
  const series = useLiveBandwidthSeries('1h', samples)
  const trend = useMemo(() => totalsSince(series.points, TREND_SPAN_MS), [series.points])

  const capacity = live?.capacity_mbps ?? 0
  const peak = live ? Math.max(live.rx_bps, live.tx_bps) : null
  const pct = capacityPct(peak, capacity)
  const tone = thresholdTone(pct, warnPct)

  return (
    <StatTile
      className={className}
      label={t('kpi.bandwidth.label')}
      icon={<Activity />}
      tone={tone}
      to={to}
      loading={!live}
      value={<LiveRates rx={live?.rx_bps} tx={live?.tx_bps} className="text-[0.72em]" />}
      hint={
        pct !== null
          ? t('kpi.bandwidth.ofCapacity', {
              pct: formatPercent(pct, { decimals: 0 }),
              capacity: formatMbps(capacity),
            })
          : t('kpi.bandwidth.noCapacity')
      }
      sparkline={
        trend.length > 1 ? (
          <Sparkline data={trend} height={24} label={t('kpi.bandwidth.trend')} />
        ) : (
          <div aria-hidden className="h-6" />
        )
      }
    />
  )
}
