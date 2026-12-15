import { History, SearchX } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import type { StatusEventListParams } from '@/api/types'
import { Pagination } from '@/components/data/Pagination'
import { useListParams } from '@/components/data/useListParams'
import { Button } from '@/components/ui/Button'
import { EmptyState } from '@/components/ui/EmptyState'
import { ErrorState } from '@/components/ui/ErrorState'
import { PageHeader } from '@/components/ui/PageHeader'
import { Skeleton } from '@/components/ui/Skeleton'

import { EventsFilters } from '../components/events/EventsFilters'
import { EventsTimeline } from '../components/events/EventsTimeline'
import { useDayRangeParam } from '../hooks/useDayRangeParam'
import { dayRangeParams } from '../lib/dateRange'
import { parseId } from '../lib/filters'
import { useStatusEvents } from '../statusApi'

const FILTERS = ['asset_id', 'monitor_id', 'from', 'to'] as const

/** /monitoring/events: every status transition, grouped by day, refreshed live. */
export function StatusEventsPage() {
  const { t } = useTranslation('monitoring')
  const list = useListParams<(typeof FILTERS)[number]>({ filters: FILTERS, defaultLimit: 100 })
  const assetId = parseId(list.filters.asset_id)
  const monitorId = parseId(list.filters.monitor_id)
  const [range, setRange] = useDayRangeParam()
  const params: StatusEventListParams = {
    asset_id: assetId ?? undefined,
    monitor_id: monitorId ?? undefined,
    ...dayRangeParams(range),
    limit: list.limit,
    offset: list.offset,
  }
  const events = useStatusEvents(params)
  const items = events.data?.items

  return (
    <>
      <PageHeader title={t('events.title')} description={t('events.description')} />
      <EventsFilters
        assetId={assetId}
        monitorId={monitorId}
        range={range}
        onAsset={(id) => list.setFilter('asset_id', id)}
        onMonitor={(id) => list.setFilter('monitor_id', id)}
        onRange={setRange}
      />
      <div aria-busy={events.isFetching} className="flex flex-col gap-4">
        {events.isError && !events.data ? (
          <div className="panel">
            <ErrorState error={events.error} onRetry={() => void events.refetch()} />
          </div>
        ) : !items ? (
          <TimelineSkeleton />
        ) : items.length === 0 ? (
          <div className="panel">
            {list.isFiltered ? (
              <EmptyState
                icon={<SearchX />}
                title={t('events.noMatch')}
                description={t('events.noMatchHint')}
                action={<Button onClick={list.clearFilters}>{t('common:filters.clearAll')}</Button>}
              />
            ) : (
              <EmptyState
                icon={<History />}
                title={t('events.empty')}
                description={t('events.emptyHint')}
              />
            )}
          </div>
        ) : (
          <>
            <EventsTimeline events={items} />
            <Pagination
              total={events.data?.total ?? 0}
              limit={list.limit}
              offset={list.offset}
              onOffsetChange={(offset) => {
                list.setOffset(offset)
                window.scrollTo({ top: 0 })
              }}
              onLimitChange={list.setLimit}
              pageSizes={[50, 100, 200]}
            />
          </>
        )}
      </div>
    </>
  )
}

function TimelineSkeleton() {
  return (
    <div aria-hidden className="panel">
      <div className="border-b border-line-subtle px-4 py-2.5">
        <Skeleton className="h-4 w-32" />
      </div>
      <div className="flex flex-col gap-4 px-5 py-4">
        {[0, 1, 2, 3, 4].map((i) => (
          <div key={i} className="flex items-center gap-4">
            <Skeleton className="h-3.5 w-12" />
            <Skeleton className="h-4" style={{ width: `${30 + ((i * 17) % 35)}%` }} />
            <Skeleton className="h-5 w-24" />
          </div>
        ))}
      </div>
    </div>
  )
}
