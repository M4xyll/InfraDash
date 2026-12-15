import { useTranslation } from 'react-i18next'

import { AreaChart } from '@/components/data/charts/AreaChart'
import { formatBitrate, formatMbps } from '@/lib/format'

import { BPS_PER_MBPS, peakOf, showCapacityLine } from '../lib/rates'
import type { RatePoint } from '../lib/rollingBuffer'

export interface RollingChartProps {
  points: readonly RatePoint[]
  capacityMbps: number | null | undefined
  loading: boolean
}

/** Last 10 minutes of fleet traffic, advancing with each live sample. */
export function RollingChart({ points, capacityMbps, loading }: RollingChartProps) {
  const { t } = useTranslation('bandwidth')
  const capacity =
    capacityMbps && showCapacityLine(peakOf(points), capacityMbps)
      ? [
          {
            y: capacityMbps * BPS_PER_MBPS,
            label: t('chart.capacity', { value: formatMbps(capacityMbps) }),
          },
        ]
      : undefined
  return (
    <AreaChart<RatePoint>
      data={loading && points.length === 0 ? undefined : points}
      series={[
        { key: 'rx_bps', label: t('live.inbound') },
        { key: 'tx_bps', label: t('live.outbound') },
      ]}
      format={(v) => formatBitrate(v)}
      range="1h"
      height={200}
      loading={loading && points.length === 0}
      referenceLines={capacity}
      ariaLabel={t('live.chartAria')}
    />
  )
}
