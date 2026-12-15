import { Activity } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import type { BandwidthPoint, TimeRange } from '@/api/types'
import { AreaChart, type ChartReferenceLine } from '@/components/data/charts'
import { TimeRangePicker } from '@/components/data/TimeRangePicker'
import { Bitrate, Bytes } from '@/components/data/Units'
import { ErrorState } from '@/components/ui/ErrorState'
import { formatBitrate, formatMbps } from '@/lib/format'

import { showCapacityLine } from '../../../lib/bandwidthChart'
import { useAssetBandwidth } from '../../../relatedApi'
import { ChartCard } from '../../shared/ChartCard'

import { RxTxStat } from './RxTxStat'

/** Traffic history of the asset with its 95th percentile and capacity. */
export function BandwidthHistoryCard({
  assetId,
  capacityMbps,
  range,
  onRangeChange,
}: {
  assetId: string
  capacityMbps: number | null
  range: TimeRange
  onRangeChange: (range: TimeRange) => void
}) {
  const { t } = useTranslation('inventory')
  const history = useAssetBandwidth(assetId, range, { enabled: true })
  const stats = history.data?.stats
  const lines: ChartReferenceLine[] = []
  if (stats && stats.rx_p95 > 0) {
    lines.push({
      y: stats.rx_p95,
      label: t('network.p95In', { value: formatBitrate(stats.rx_p95) }),
    })
  }
  if (stats && stats.tx_p95 > 0) {
    lines.push({
      y: stats.tx_p95,
      label: t('network.p95Out', { value: formatBitrate(stats.tx_p95) }),
    })
  }
  const capacityLine = showCapacityLine(stats, capacityMbps)
  if (capacityLine && capacityMbps) {
    lines.push({
      y: capacityMbps * 1_000_000,
      label: t('common:charts.capacity', { value: formatMbps(capacityMbps) }),
    })
  }
  return (
    <ChartCard
      title={
        <span className="inline-flex items-center gap-2">
          <Activity className="size-4 text-fg-subtle" aria-hidden />
          {t('network.bandwidth')}
        </span>
      }
      actions={
        <span className="flex items-center gap-3">
          {!capacityLine && capacityMbps ? (
            <span className="hidden text-xs text-fg-subtle sm:inline">
              {t('common:charts.capacity', { value: formatMbps(capacityMbps) })}
            </span>
          ) : null}
          <TimeRangePicker value={range} onChange={onRangeChange} size="sm" />
        </span>
      }
    >
      {history.error ? (
        <ErrorState error={history.error} onRetry={() => void history.refetch()} size="compact" />
      ) : (
        <div className="flex flex-col gap-4">
          <AreaChart<BandwidthPoint>
            data={history.data?.points}
            loading={history.isPending}
            range={range}
            height={240}
            format={(v) => formatBitrate(v)}
            ariaLabel={t('network.bandwidth')}
            referenceLines={lines}
            series={[
              { key: 'rx_bps', label: t('live.inbound') },
              { key: 'tx_bps', label: t('live.outbound') },
            ]}
          />
          <dl className="grid grid-cols-2 gap-x-4 gap-y-3 border-t border-line-subtle pt-3 text-sm sm:grid-cols-4">
            <RxTxStat
              label={t('network.average')}
              rx={<Bitrate bps={stats?.rx_avg} />}
              tx={<Bitrate bps={stats?.tx_avg} />}
            />
            <RxTxStat
              label={t('network.peak')}
              rx={<Bitrate bps={stats?.rx_max} />}
              tx={<Bitrate bps={stats?.tx_max} />}
            />
            <RxTxStat
              label={t('network.p95')}
              rx={<Bitrate bps={stats?.rx_p95} />}
              tx={<Bitrate bps={stats?.tx_p95} />}
            />
            <RxTxStat
              label={t('network.transferred')}
              rx={<Bytes value={stats?.rx_bytes} />}
              tx={<Bytes value={stats?.tx_bytes} />}
            />
          </dl>
        </div>
      )}
    </ChartCard>
  )
}
