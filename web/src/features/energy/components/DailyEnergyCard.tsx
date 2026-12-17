import { ChartColumn } from 'lucide-react'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { formatDateFnsLocalized } from '@/components/data/charts/timeFormat'
import { Card, CardBody, CardHeader } from '@/components/ui/Card'
import { EmptyState } from '@/components/ui/EmptyState'
import { ErrorState } from '@/components/ui/ErrorState'
import { useNow } from '@/lib/hooks/useNow'

import { useEnergyDaily } from '../api'
import { dailyStats, toDailyPoints } from '../lib/dailyChart'
import { formatMoneyList } from '../lib/money'
import { dayAsLocalDate, monthAsLocalDate, utcDayOf, utcMonthOf } from '../lib/months'
import { formatEnergy } from '../lib/units'
import { DailyChart } from './DailyChart'
import { MonthPicker } from './MonthPicker'

/** Energy per UTC day of a month (all servers, or one), with a month picker. */
export function DailyEnergyCard({
  assetId,
  title,
  className,
}: {
  assetId?: string
  title: string
  className?: string
}) {
  const { t } = useTranslation('energy')
  const now = useNow(60 * 60_000)
  const currentMonth = utcMonthOf(now)
  const [picked, setPicked] = useState<string | null>(null)
  const month = picked ?? currentMonth
  const daily = useEnergyDaily({ month, asset_id: assetId })
  const today = utcDayOf(now)
  const data = daily.data && daily.data.month === month ? daily.data : undefined
  const points = useMemo(() => (data ? toDailyPoints(data, today) : undefined), [data, today])
  const stats = points ? dailyStats(points) : null
  const monthLabel = formatDateFnsLocalized(monthAsLocalDate(month), 'LLLL yyyy')

  let description = t('daily.description')
  if (data && stats) {
    description =
      data.total_kwh > 0
        ? t('daily.summary', {
            energy: formatEnergy(data.total_kwh),
            cost: formatMoneyList(data.costs),
          })
        : t('daily.none')
  }

  return (
    <Card className={className}>
      <CardHeader
        icon={<ChartColumn />}
        title={title}
        description={description}
        actions={
          <MonthPicker
            month={month}
            latest={currentMonth}
            onChange={(m) => setPicked(m === currentMonth ? null : m)}
          />
        }
      />
      <CardBody aria-busy={daily.isFetching}>
        {daily.isError && !daily.data ? (
          <ErrorState error={daily.error} onRetry={() => void daily.refetch()} size="compact" />
        ) : data && data.total_kwh === 0 ? (
          <EmptyState
            size="compact"
            icon={<ChartColumn />}
            title={t('daily.emptyTitle', { month: monthLabel })}
            description={t('daily.emptyDescription')}
          />
        ) : (
          <>
            <DailyChart
              points={points}
              loading={!points}
              ariaLabel={t('daily.aria', { month: monthLabel })}
            />
            {stats?.peak ? (
              <p className="mt-3 text-xs text-fg-subtle">
                {t('daily.stats', {
                  average: formatEnergy(stats.averageKwh),
                  peak: formatEnergy(stats.peak.kwh),
                  day: formatDateFnsLocalized(dayAsLocalDate(stats.peak.day), 'd MMMM'),
                })}
              </p>
            ) : null}
          </>
        )}
      </CardBody>
    </Card>
  )
}
