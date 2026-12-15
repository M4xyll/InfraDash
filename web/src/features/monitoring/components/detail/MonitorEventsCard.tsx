import { History } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'

import { Card, CardHeader } from '@/components/ui/Card'
import { EmptyState } from '@/components/ui/EmptyState'
import { ErrorState } from '@/components/ui/ErrorState'
import { SkeletonText } from '@/components/ui/Skeleton'

import { useStatusEvents } from '../../statusApi'
import { StatusEventRow } from '../events/StatusEventRow'

const LIMIT = 15

/** Latest status transitions of one monitor (live through the `status` topic). */
export function MonitorEventsCard({ monitorId }: { monitorId: string }) {
  const { t } = useTranslation('monitoring')
  const events = useStatusEvents({ monitor_id: monitorId, limit: LIMIT, offset: 0 })
  const total = events.data?.total ?? 0
  return (
    <Card>
      <CardHeader
        icon={<History />}
        title={t('detail.events')}
        description={t('detail.eventsHint')}
        actions={
          total > 0 ? (
            <Link
              to={`/monitoring/events?monitor_id=${monitorId}`}
              className="text-xs font-medium text-accent-ink underline-offset-2 hover:underline"
            >
              {t('detail.allEvents', { count: total })}
            </Link>
          ) : null
        }
      />
      {events.error && !events.data ? (
        <ErrorState error={events.error} onRetry={() => void events.refetch()} size="compact" />
      ) : events.isPending ? (
        <SkeletonText lines={4} className="p-4" />
      ) : total === 0 ? (
        <EmptyState
          size="compact"
          icon={<History />}
          title={t('detail.noEvents')}
          description={t('detail.noEventsHint')}
        />
      ) : (
        <ul className="px-4 py-1.5">
          {events.data?.items.map((e) => (
            <StatusEventRow key={e.id} event={e} hideMonitor time="relative" />
          ))}
        </ul>
      )}
    </Card>
  )
}
