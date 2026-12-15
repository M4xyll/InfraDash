import { CalendarRange } from 'lucide-react'
import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import type { MonitorResults, TimeRange } from '@/api/types'
import { StatusDot } from '@/components/data/StatusDot'
import { Card, CardBody, CardHeader } from '@/components/ui/Card'
import { ErrorState } from '@/components/ui/ErrorState'
import { Skeleton } from '@/components/ui/Skeleton'
import { formatPercent } from '@/lib/format'

import { bucketOptionsFor, bucketResults, summarizeBuckets } from '../../lib/availability'
import { AvailabilityStrip } from './AvailabilityStrip'

export interface AvailabilityCardProps {
  results: MonitorResults | undefined
  range: TimeRange
  /** Fetch time of `results` (end of the strip). */
  updatedAt: number
  loading: boolean
  error: unknown
  onRetry: () => void
}

/** Availability over the selected range as a strip of green / red / grey bars. */
export function AvailabilityCard({
  results,
  range,
  updatedAt,
  loading,
  error,
  onRetry,
}: AvailabilityCardProps) {
  const { t } = useTranslation('monitoring')
  const buckets = useMemo(
    () => bucketResults(results?.points ?? [], bucketOptionsFor(range, updatedAt)),
    [results, range, updatedAt],
  )
  const summary = summarizeBuckets(buckets)
  const uptime = formatPercent(results?.uptime_pct ?? summary.uptimePct, { decimals: 2 })
  return (
    <Card>
      <CardHeader
        icon={<CalendarRange />}
        title={t('availability.title')}
        description={t(`common:timeRange.long.${range}`)}
        actions={
          <ul className="hidden items-center gap-3 text-2xs text-fg-subtle sm:flex">
            <li className="flex items-center gap-1">
              <StatusDot tone="up" size="sm" /> {t('availability.legendUp')}
            </li>
            <li className="flex items-center gap-1">
              <StatusDot tone="down" size="sm" pulse={false} /> {t('availability.legendDown')}
            </li>
            <li className="flex items-center gap-1">
              <StatusDot tone="unknown" size="sm" /> {t('availability.legendEmpty')}
            </li>
          </ul>
        }
      />
      <CardBody className="flex flex-col gap-3">
        {error && !results ? (
          <ErrorState error={error} onRetry={onRetry} size="compact" />
        ) : loading && !results ? (
          <>
            <Skeleton className="h-5 w-40" />
            <Skeleton className="h-9 w-full" />
            <Skeleton className="h-4 w-full" />
          </>
        ) : (
          <>
            <p className="flex flex-wrap items-baseline gap-x-3 gap-y-1">
              <span className="numeric text-xl font-display text-fg">{uptime}</span>
              <span className="text-xs text-fg-subtle">
                {summary.downBuckets > 0
                  ? t('availability.incidents', { count: summary.downBuckets })
                  : summary.total > 0
                    ? t('availability.noIncident')
                    : t('availability.noChecks')}
              </span>
            </p>
            <AvailabilityStrip
              buckets={buckets}
              label={t('availability.summary', {
                uptime,
                count: summary.downBuckets,
                range: t(`common:timeRange.long.${range}`),
              })}
            />
          </>
        )}
      </CardBody>
    </Card>
  )
}
