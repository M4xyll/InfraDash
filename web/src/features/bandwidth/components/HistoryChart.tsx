import { useTranslation } from 'react-i18next'

import type { BandwidthHistory, BandwidthPoint, TimeRange } from '@/api/types'
import type { ChartReferenceLine } from '@/components/data/charts'
import { AreaChart } from '@/components/data/charts/AreaChart'
import { formatBitrate, formatMbps } from '@/lib/format'

import { BPS_PER_MBPS, p95Reference, peakOf, showCapacityLine } from '../lib/rates'

export interface HistoryChartProps {
  history: BandwidthHistory | undefined
  range: TimeRange
  capacityMbps: number | null | undefined
  loading: boolean
  height?: number
}

/** Inbound / outbound over the range, with the 95th percentile (and capacity when close). */
export function HistoryChart({
  history,
  range,
  capacityMbps,
  loading,
  height = 260,
}: HistoryChartProps) {
  const { t } = useTranslation('bandwidth')
  const points = history?.points
  const lines: ChartReferenceLine[] = []
  const p95 = p95Reference(history?.stats)
  if (p95) {
    lines.push({
      y: p95.bps,
      label: t(p95.direction === 'rx' ? 'chart.p95In' : 'chart.p95Out', {
        value: formatBitrate(p95.bps),
      }),
    })
  }
  if (points && capacityMbps && showCapacityLine(peakOf(points), capacityMbps)) {
    lines.push({
      y: capacityMbps * BPS_PER_MBPS,
      label: t('chart.capacity', { value: formatMbps(capacityMbps) }),
    })
  }
  return (
    <AreaChart<BandwidthPoint>
      data={points}
      series={[
        { key: 'rx_bps', label: t('live.inbound') },
        { key: 'tx_bps', label: t('live.outbound') },
      ]}
      format={(v) => formatBitrate(v)}
      range={range}
      height={height}
      loading={loading && !points}
      referenceLines={lines}
      ariaLabel={t('chart.historyAria', { range: t(`common:timeRange.long.${range}`) })}
    />
  )
}
