import { CalendarDays } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import type { MonitorUptime, MonitorUptimeDay } from '@/api/types'
import { Card, CardBody, CardHeader } from '@/components/ui/Card'
import { ErrorState } from '@/components/ui/ErrorState'
import { Skeleton } from '@/components/ui/Skeleton'
import { cn } from '@/lib/cn'
import { formatPercent } from '@/lib/format'

export interface UptimeHeatmapProps {
  uptime: MonitorUptime | undefined
  loading: boolean
  error: unknown
  onRetry: () => void
}

/** Colour of one day cell, from its uptime. */
function dayClass(day: MonitorUptimeDay): string {
  if (day.uptime_pct === null) return 'bg-surface-2'
  if (day.uptime_pct >= 99.995) return 'bg-up-solid'
  if (day.uptime_pct >= 99) return 'bg-up/60'
  if (day.uptime_pct > 0) return 'bg-degraded-solid'
  return 'bg-down-solid'
}

/**
 * Status-page style calendar of the last N days: one cell per UTC day,
 * coloured by the day's uptime (dense grid, no-data days in grey).
 */
export function UptimeHeatmap({ uptime, loading, error, onRetry }: UptimeHeatmapProps) {
  const { t } = useTranslation('monitoring')
  const days = uptime?.days ?? []
  const overall = formatPercent(uptime?.uptime_pct ?? null, { decimals: 2 })
  return (
    <Card>
      <CardHeader
        icon={<CalendarDays />}
        title={t('heatmap.title', { days: days.length })}
        actions={
          days.length > 0 ? (
            <span className="numeric text-sm font-medium text-fg">{overall}</span>
          ) : null
        }
      />
      <CardBody className="flex flex-col gap-3">
        {error && !uptime ? (
          <ErrorState error={error} onRetry={onRetry} size="compact" />
        ) : loading && !uptime ? (
          <Skeleton className="h-16 w-full" />
        ) : days.length === 0 ? (
          <p className="text-sm text-fg-subtle">{t('heatmap.noData')}</p>
        ) : (
          <>
            <div
              role="img"
              aria-label={t('heatmap.title', { days: days.length })}
              className="grid grid-flow-row grid-cols-[repeat(30,minmax(0,1fr))] gap-[3px]"
            >
              {days.map((day) => {
                const label =
                  day.uptime_pct === null
                    ? t('heatmap.dayNoData', { date: day.date })
                    : t('heatmap.dayTooltip', {
                        date: day.date,
                        uptime: formatPercent(day.uptime_pct, { decimals: 2 }),
                        checks: day.checks,
                      })
                return (
                  <span
                    key={day.date}
                    title={label}
                    className={cn('aspect-square h-auto w-full rounded-[2px]', dayClass(day))}
                  />
                )
              })}
            </div>
            <ul className="flex flex-wrap items-center gap-3 text-2xs text-fg-subtle">
              <li className="flex items-center gap-1">
                <span className="size-2 rounded-[2px] bg-up-solid" aria-hidden />{' '}
                {t('heatmap.legendFull')}
              </li>
              <li className="flex items-center gap-1">
                <span className="size-2 rounded-[2px] bg-degraded-solid" aria-hidden />{' '}
                {t('heatmap.legendPartial')}
              </li>
              <li className="flex items-center gap-1">
                <span className="size-2 rounded-[2px] bg-down-solid" aria-hidden />{' '}
                {t('heatmap.legendDown')}
              </li>
              <li className="flex items-center gap-1">
                <span className="size-2 rounded-[2px] bg-surface-2" aria-hidden />{' '}
                {t('heatmap.legendEmpty')}
              </li>
            </ul>
          </>
        )}
      </CardBody>
    </Card>
  )
}
