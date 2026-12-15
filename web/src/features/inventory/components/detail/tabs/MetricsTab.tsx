import { LineChart as LineChartIcon } from 'lucide-react'
import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import type { TimeRange } from '@/api/types'
import { AreaChart, LineChart } from '@/components/data/charts'
import { TimeRangePicker } from '@/components/data/TimeRangePicker'
import { EmptyState } from '@/components/ui/EmptyState'
import { ErrorState } from '@/components/ui/ErrorState'
import { formatBitrate, formatBytes, formatNumber, formatPercent } from '@/lib/format'

import {
  hasSeries,
  latestMemoryTotal,
  toMetricChartPoints,
  type MetricChartPoint,
} from '../../../lib/metricsChart'
import { useAssetMetrics } from '../../../relatedApi'
import { ChartCard } from '../../shared/ChartCard'

const pct = (v: number | null | undefined) => formatPercent(v, { decimals: 0 })

/** CPU, memory, disk, load and network history (GET /metrics/assets/{id}). */
export function MetricsTab({
  assetId,
  range,
  onRangeChange,
}: {
  assetId: string
  range: TimeRange
  onRangeChange: (range: TimeRange) => void
}) {
  const { t } = useTranslation('inventory')
  const metrics = useAssetMetrics(assetId, range, { enabled: true })
  const points = useMemo(
    () => (metrics.data ? toMetricChartPoints(metrics.data.points) : undefined),
    [metrics.data],
  )
  const memTotal = metrics.data ? latestMemoryTotal(metrics.data.points) : null
  const loading = metrics.isPending || metrics.isPlaceholderData

  const header = (
    <div className="flex flex-wrap items-center justify-between gap-2 pb-3">
      <p className="text-sm text-fg-subtle">{t('metrics.description')}</p>
      <TimeRangePicker value={range} onChange={onRangeChange} />
    </div>
  )
  if (metrics.error) {
    return (
      <>
        {header}
        <div className="panel">
          <ErrorState error={metrics.error} onRetry={() => void metrics.refetch()} size="compact" />
        </div>
      </>
    )
  }
  if (points && points.length === 0) {
    return (
      <>
        {header}
        <div className="panel">
          <EmptyState
            size="compact"
            icon={<LineChartIcon />}
            title={t('metrics.emptyTitle')}
            description={t('metrics.emptyDescription')}
          />
        </div>
      </>
    )
  }
  const show = (key: keyof MetricChartPoint) => !points || hasSeries(points, key)
  return (
    <>
      {header}
      <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
        {show('cpu_pct') ? (
          <ChartCard title={t('metrics.cpu')}>
            <AreaChart<MetricChartPoint>
              data={points}
              loading={loading && !points}
              range={range}
              format={pct}
              yDomain={[0, 100]}
              ariaLabel={t('metrics.cpu')}
              series={[{ key: 'cpu_pct', label: t('metrics.cpu') }]}
            />
          </ChartCard>
        ) : null}
        {show('mem_pct') ? (
          <ChartCard
            title={t('metrics.memory')}
            // In the header row (not a subtitle) so both charts of the row start at the same height.
            actions={
              memTotal ? (
                <span className="text-xs text-fg-subtle">
                  {t('metrics.memoryTotal', { value: formatBytes(memTotal) })}
                </span>
              ) : undefined
            }
          >
            <AreaChart<MetricChartPoint>
              data={points}
              loading={loading && !points}
              range={range}
              format={pct}
              yDomain={[0, 100]}
              ariaLabel={t('metrics.memory')}
              series={[{ key: 'mem_pct', label: t('metrics.memory'), color: 'var(--c-chart-2)' }]}
            />
          </ChartCard>
        ) : null}
        {show('disk_pct') ? (
          <ChartCard title={t('metrics.disk')}>
            <LineChart<MetricChartPoint>
              data={points}
              loading={loading && !points}
              range={range}
              format={pct}
              yDomain={[0, 100]}
              ariaLabel={t('metrics.disk')}
              series={[{ key: 'disk_pct', label: t('metrics.disk'), color: 'var(--c-chart-3)' }]}
            />
          </ChartCard>
        ) : null}
        {show('load1') ? (
          <ChartCard title={t('metrics.load')}>
            <LineChart<MetricChartPoint>
              data={points}
              loading={loading && !points}
              range={range}
              format={(v) => formatNumber(v, { decimals: 2 })}
              ariaLabel={t('metrics.load')}
              series={[{ key: 'load1', label: t('metrics.load'), color: 'var(--c-chart-4)' }]}
            />
          </ChartCard>
        ) : null}
        {show('net_rx_bps') || show('net_tx_bps') ? (
          <ChartCard title={t('metrics.network')} className="lg:col-span-2">
            <AreaChart<MetricChartPoint>
              data={points}
              loading={loading && !points}
              range={range}
              format={(v) => formatBitrate(v)}
              ariaLabel={t('metrics.network')}
              series={[
                { key: 'net_rx_bps', label: t('live.inbound') },
                { key: 'net_tx_bps', label: t('live.outbound') },
              ]}
            />
          </ChartCard>
        ) : null}
      </div>
    </>
  )
}
