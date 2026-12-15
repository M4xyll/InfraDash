import { ChartArea } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import type { TimeRange } from '@/api/types'
import { TimeRangePicker } from '@/components/data/TimeRangePicker'
import { Card, CardBody, CardHeader } from '@/components/ui/Card'
import { ErrorState } from '@/components/ui/ErrorState'
import { SectionHeader } from '@/components/ui/SectionHeader'

import { useBandwidthHistory } from '../api'
import { HistoryChart } from './HistoryChart'
import { StatsCards } from './StatsCards'

export interface HistorySectionProps {
  range: TimeRange
  onRangeChange: (range: TimeRange) => void
  capacityMbps: number | null | undefined
}

/** Total traffic of the servers over a range: statistics and chart with p95. */
export function HistorySection({ range, onRangeChange, capacityMbps }: HistorySectionProps) {
  const { t } = useTranslation('bandwidth')
  const history = useBandwidthHistory(null, range, { keepPrevious: true })
  const stale = history.isPlaceholderData
  return (
    <section aria-labelledby="bandwidth-history" className="flex flex-col gap-4">
      <SectionHeader
        className="pb-0"
        title={<span id="bandwidth-history">{t('history.title')}</span>}
        description={t('history.description')}
        actions={<TimeRangePicker value={range} onChange={onRangeChange} size="sm" />}
      />
      {history.isError && !history.data ? (
        <div className="panel">
          <ErrorState error={history.error} onRetry={() => void history.refetch()} />
        </div>
      ) : (
        <div
          aria-busy={history.isFetching}
          className={stale ? 'opacity-60 transition-opacity' : 'transition-opacity'}
        >
          <div className="flex flex-col gap-4">
            <StatsCards stats={history.data?.stats} loading={history.isPending} />
            <Card>
              <CardHeader
                icon={<ChartArea />}
                title={t('history.chartTitle')}
                description={t(`common:timeRange.long.${range}`)}
              />
              <CardBody>
                <HistoryChart
                  history={history.data}
                  range={range}
                  capacityMbps={capacityMbps}
                  loading={history.isPending}
                />
              </CardBody>
            </Card>
          </div>
        </div>
      )}
    </section>
  )
}
