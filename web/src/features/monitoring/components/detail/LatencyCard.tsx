import { Timer } from 'lucide-react'
import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import type { MonitorResults, TimeRange } from '@/api/types'
import { LineChart } from '@/components/data/charts/LineChart'
import { Card, CardBody, CardHeader } from '@/components/ui/Card'
import { EmptyState } from '@/components/ui/EmptyState'
import { ErrorState } from '@/components/ui/ErrorState'

import { formatLatency } from '../../lib/format'
import { latencyStats, toLatencySeries, type LatencyDatum } from '../../lib/latency'

export interface LatencyCardProps {
  results: MonitorResults | undefined
  range: TimeRange
  loading: boolean
  error: unknown
  onRetry: () => void
}

/** Response time of passing checks; failures are gaps, p95 is a dashed reference. */
export function LatencyCard({ results, range, loading, error, onRetry }: LatencyCardProps) {
  const { t } = useTranslation('monitoring')
  const series = useMemo(() => toLatencySeries(results?.points ?? []), [results])
  const stats = useMemo(() => latencyStats(results?.points ?? []), [results])
  const empty = results !== undefined && stats.count === 0

  return (
    <Card>
      <CardHeader
        icon={<Timer />}
        title={t('latency.title')}
        description={t('latency.description')}
        actions={
          stats.count > 0 ? (
            <dl className="hidden items-baseline gap-4 text-xs sm:flex">
              {(
                [
                  ['avg', results?.avg_latency_ms ?? null],
                  ['p95', stats.p95],
                  ['max', stats.max],
                ] as const
              ).map(([key, value]) => (
                <div key={key} className="flex items-baseline gap-1.5">
                  <dt className="text-fg-subtle">{t(`latency.${key}`)}</dt>
                  <dd className="numeric font-medium text-fg">{formatLatency(value)}</dd>
                </div>
              ))}
            </dl>
          ) : null
        }
      />
      <CardBody>
        {error && !results ? (
          <ErrorState error={error} onRetry={onRetry} size="compact" />
        ) : empty ? (
          <EmptyState
            size="compact"
            icon={<Timer />}
            title={t('latency.empty')}
            description={t('latency.emptyHint')}
          />
        ) : (
          <LineChart<LatencyDatum>
            data={loading && !results ? undefined : series}
            series={[{ key: 'latency', label: t('latency.series') }]}
            format={formatLatency}
            range={range}
            height={240}
            loading={loading && !results}
            referenceLines={
              stats.p95 !== null && stats.count >= 20
                ? [
                    {
                      y: stats.p95,
                      label: t('latency.p95Line', { value: formatLatency(stats.p95) }),
                    },
                  ]
                : undefined
            }
            ariaLabel={t('latency.aria', { range: t(`common:timeRange.long.${range}`) })}
          />
        )}
      </CardBody>
    </Card>
  )
}
