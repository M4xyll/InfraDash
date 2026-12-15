import { ArrowRight, History } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'

import type { StatusEvent } from '@/api/types'
import { StatusBadge } from '@/components/data/StatusBadge'
import { TimeAgo } from '@/components/data/TimeAgo'
import { Card, CardBody, CardHeader } from '@/components/ui/Card'
import { EmptyState } from '@/components/ui/EmptyState'
import { ErrorState } from '@/components/ui/ErrorState'
import { SkeletonText } from '@/components/ui/Skeleton'

/** Status kind of an event: monitor transitions use the monitor vocabulary. */
function eventKind(event: StatusEvent) {
  return event.monitor ? 'monitor' : 'asset'
}

/** Recent status transitions of the asset and its monitors, newest first. */
export function StatusEventsList({
  events,
  loading,
  error,
  onRetry,
}: {
  events: readonly StatusEvent[] | undefined
  loading: boolean
  error: unknown
  onRetry: () => void
}) {
  const { t } = useTranslation('inventory')
  return (
    <Card>
      <CardHeader
        icon={<History />}
        title={t('monitoring.events')}
        actions={
          <Link
            to="/monitoring/events"
            className="text-xs text-fg-subtle underline-offset-2 hover:text-fg hover:underline"
          >
            {t('monitoring.allEvents')}
          </Link>
        }
      />
      <CardBody>
        {error ? (
          <ErrorState error={error} onRetry={onRetry} size="compact" />
        ) : loading || !events ? (
          <SkeletonText lines={4} />
        ) : events.length === 0 ? (
          <EmptyState size="compact" icon={<History />} title={t('monitoring.noEvents')} />
        ) : (
          <ol className="relative flex flex-col gap-3 border-l border-line-subtle pl-4">
            {events.map((e) => (
              <li key={e.id} className="relative flex flex-col gap-1">
                <span
                  aria-hidden
                  className="absolute top-1.5 -left-[1.3rem] size-2 rounded-full border-2 border-surface-1 bg-line-strong"
                />
                <div className="flex flex-wrap items-center gap-1.5">
                  <StatusBadge kind={eventKind(e)} status={e.from_status} variant="plain" />
                  <ArrowRight
                    className="size-3 text-fg-faint"
                    role="img"
                    aria-label={t('monitoring.to')}
                  />
                  <StatusBadge kind={eventKind(e)} status={e.to_status} />
                  <TimeAgo date={e.occurred_at} className="ml-auto text-xs text-fg-subtle" />
                </div>
                <p className="text-xs text-fg-subtle">
                  {e.monitor ? (
                    <span className="font-medium text-fg-muted">{e.monitor.name} · </span>
                  ) : null}
                  {e.reason || t('monitoring.noReason')}
                </p>
              </li>
            ))}
          </ol>
        )}
      </CardBody>
    </Card>
  )
}
