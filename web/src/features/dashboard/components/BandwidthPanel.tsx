import { Activity } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import type { Overview, TimeRange } from '@/api/types'
import { BandwidthChart } from '@/components/data/charts/BandwidthChart'
import { TimeRangePicker } from '@/components/data/TimeRangePicker'
import { Card, CardBody, CardHeader } from '@/components/ui/Card'
import { EmptyState } from '@/components/ui/EmptyState'
import { ErrorState } from '@/components/ui/ErrorState'
import { PERMISSIONS } from '@/lib/permissions'

import { useBandwidthStream } from '../hooks/useBandwidthStream'
import { useElementHeight } from '../hooks/useElementHeight'
import { useLinkIf } from '../hooks/useLinkIf'
import { useLiveBandwidth } from '../hooks/useLiveBandwidth'
import { STREAM_WINDOW_MS, useLiveBandwidthSeries } from '../hooks/useLiveBandwidthSeries'
import { BandwidthStats } from './BandwidthStats'
import { PanelLink } from './PanelLink'
import { TopConsumers } from './TopConsumers'

const RANGES: readonly TimeRange[] = ['1h', '24h']
/** Minimum plot height; the chart grows into the card's spare height. */
const CHART_HEIGHT = 220
/** Legend row and gap the chart draws above its plot. */
const LEGEND_PX = 36

/** Fleet traffic over 1 h / 24 h, extended live, with the busiest assets. */
export function BandwidthPanel({
  overview,
  className,
}: {
  overview: Overview | undefined
  className?: string
}) {
  const { t } = useTranslation('dashboard')
  const [range, setRange] = useState<TimeRange>('1h')
  const live = useLiveBandwidth(overview)
  const samples = useBandwidthStream(STREAM_WINDOW_MS, live)
  const series = useLiveBandwidthSeries(range, samples)
  const details = useLinkIf(PERMISSIONS.metricsRead, '/bandwidth')
  const [chartBox, boxHeight] = useElementHeight<HTMLDivElement>()
  const waiting = !series.loading && series.points.length < 2

  return (
    <Card className={className}>
      <CardHeader
        icon={<Activity />}
        title={t('bandwidth.title')}
        description={t('bandwidth.description')}
        actions={
          <>
            <TimeRangePicker value={range} onChange={setRange} ranges={RANGES} size="sm" />
            <PanelLink to={details}>{t('bandwidth.details')}</PanelLink>
          </>
        }
      />
      <CardBody className="grid grid-cols-[minmax(0,1fr)] gap-6 xl:grid-cols-[minmax(0,1fr)_15rem]">
        <div className="flex min-w-0 flex-col gap-4">
          <BandwidthStats rx={live?.rx_bps} tx={live?.tx_bps} stats={series.stats} />
          {waiting && series.error ? (
            <ErrorState size="compact" error={series.error} onRetry={series.refetch} />
          ) : waiting ? (
            <EmptyState
              size="compact"
              icon={<Activity />}
              title={t('bandwidth.waiting.title')}
              description={t('bandwidth.waiting.description')}
              className="min-h-64 rounded-md border border-dashed border-line"
            />
          ) : (
            // Absolute child: the box takes the card's spare height (when the
            // problems card sets the row height) without the chart feeding back.
            <div ref={chartBox} className="relative min-h-64 flex-1">
              <div className="absolute inset-0">
                <BandwidthChart
                  points={series.points}
                  range={range}
                  capacityMbps={live?.capacity_mbps}
                  height={Math.max(CHART_HEIGHT, boxHeight - LEGEND_PX)}
                  loading={series.loading}
                />
              </div>
            </div>
          )}
        </div>
        <div className="border-line-subtle xl:border-l xl:pl-6">
          <TopConsumers top={overview?.bandwidth.top ?? []} />
        </div>
      </CardBody>
    </Card>
  )
}
