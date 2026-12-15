import { useTranslation } from 'react-i18next'

import type { BandwidthPoint, TimeRange } from '@/api/types'
import { formatBitrate, formatMbps } from '@/lib/format'

import { AreaChart } from './AreaChart'

export interface BandwidthChartProps {
  points: readonly BandwidthPoint[] | undefined
  range?: TimeRange
  /** Draws a dashed capacity line (Mbps, as entered by users). */
  capacityMbps?: number | null
  height?: number
  loading?: boolean
  className?: string
}

/** Inbound (rx) / outbound (tx) traffic over time, in bits per second. */
export function BandwidthChart({
  points,
  range,
  capacityMbps,
  height = 240,
  loading,
  className,
}: BandwidthChartProps) {
  const { t } = useTranslation()
  const capacity = capacityMbps && capacityMbps > 0 ? capacityMbps * 1_000_000 : null
  return (
    <AreaChart<BandwidthPoint>
      data={points}
      range={range}
      height={height}
      loading={loading}
      className={className}
      format={(v) => formatBitrate(v, { decimals: 0 })}
      ariaLabel={t('common:charts.bandwidth')}
      series={[
        { key: 'rx_bps', label: t('common:charts.inbound') },
        { key: 'tx_bps', label: t('common:charts.outbound') },
      ]}
      referenceLines={
        capacity
          ? [
              {
                y: capacity,
                label: t('common:charts.capacity', { value: formatMbps(capacityMbps) }),
              },
            ]
          : undefined
      }
    />
  )
}
