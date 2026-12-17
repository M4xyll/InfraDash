import { ChartLine } from 'lucide-react'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import type { TimeRange } from '@/api/types'
import { AreaChart } from '@/components/data/charts'
import { TimeRangePicker } from '@/components/data/TimeRangePicker'
import { Card, CardBody, CardHeader } from '@/components/ui/Card'
import { EmptyState } from '@/components/ui/EmptyState'
import { ErrorState } from '@/components/ui/ErrorState'
import { useNow } from '@/lib/hooks/useNow'
import { TIME_RANGE_SECONDS } from '@/lib/timeRange'

import { useEnergyHistory } from '../../api'
import { powerStats, withGaps, type PowerPoint } from '../../lib/powerHistory'
import { formatPower } from '../../lib/units'

/** Average power per step over a range; gaps where the server reported nothing. */
export function PowerHistoryCard({ assetId, className }: { assetId: string; className?: string }) {
  const { t } = useTranslation('energy')
  const [range, setRange] = useState<TimeRange>('24h')
  const history = useEnergyHistory(assetId, range)
  const now = useNow(60_000)
  const data = history.data && history.data.range === range ? history.data : undefined
  const points = useMemo<PowerPoint[] | undefined>(() => {
    if (!data) return undefined
    // The range ends now: pad its start so a recent source does not fill the whole width.
    return withGaps(data, now - TIME_RANGE_SECONDS[range] * 1000)
  }, [data, range, now])
  const stats = points ? powerStats(points) : null
  const empty = data !== undefined && data.points.length === 0

  return (
    <Card className={className}>
      <CardHeader
        icon={<ChartLine />}
        title={t('history.title')}
        description={
          stats && stats.average !== null
            ? t('history.stats', {
                average: formatPower(stats.average),
                peak: formatPower(stats.peak),
                min: formatPower(stats.min),
              })
            : t(`common:timeRange.long.${range}`)
        }
        actions={<TimeRangePicker value={range} onChange={setRange} size="sm" />}
      />
      <CardBody aria-busy={history.isFetching}>
        {history.isError && !history.data ? (
          <ErrorState error={history.error} onRetry={() => void history.refetch()} size="compact" />
        ) : empty ? (
          <EmptyState
            size="compact"
            icon={<ChartLine />}
            title={t('history.emptyTitle')}
            description={t('history.emptyDescription')}
          />
        ) : (
          <AreaChart<PowerPoint>
            data={points}
            loading={!points}
            range={range}
            format={(v) => formatPower(v)}
            ariaLabel={t('history.aria', { range: t(`common:timeRange.long.${range}`) })}
            series={[{ key: 'watts', label: t('history.power') }]}
          />
        )}
      </CardBody>
    </Card>
  )
}
