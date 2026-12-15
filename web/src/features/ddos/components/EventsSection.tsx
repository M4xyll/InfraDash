import { SearchX, ShieldCheck } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import type { DDoSEvent, DDoSEventListParams, DDoSEventStatus, DDoSSummary } from '@/api/types'
import { DataTable } from '@/components/data/DataTable'
import { useListParams } from '@/components/data/useListParams'
import { Button } from '@/components/ui/Button'
import { EmptyState } from '@/components/ui/EmptyState'
import { SectionHeader } from '@/components/ui/SectionHeader'
import { useDayRangeParam } from '@/features/monitoring/hooks/useDayRangeParam'
import { dayRangeParams } from '@/features/monitoring/lib/dateRange'
import { parseId } from '@/features/monitoring/lib/filters'

import { useDdosEvents } from '../api'
import { EventFilters } from './EventFilters'
import { useEventColumns } from './useEventColumns'

const FILTERS = ['status', 'ip', 'asset_id', 'integration_id', 'from', 'to'] as const

function parseStatus(value: string | undefined): DDoSEventStatus | null {
  return value === 'active' || value === 'ended' ? value : null
}

export interface EventsSectionProps {
  providers: DDoSSummary['providers']
  selectedId: string | null
  onOpen: (event: DDoSEvent) => void
}

/** Every reported attack, filterable, newest first; a row opens the detail sheet. */
export function EventsSection({ providers, selectedId, onOpen }: EventsSectionProps) {
  const { t } = useTranslation('ddos')
  const list = useListParams<(typeof FILTERS)[number]>({ filters: FILTERS })
  const [range, setRange] = useDayRangeParam()
  const status = parseStatus(list.filters.status)
  const ip = (list.filters.ip ?? '').trim()
  const assetId = parseId(list.filters.asset_id)
  const integrationId = parseId(list.filters.integration_id)
  const params: DDoSEventListParams = {
    status: status ?? undefined,
    ip: ip || undefined,
    asset_id: assetId ?? undefined,
    integration_id: integrationId ?? undefined,
    ...dayRangeParams(range),
    limit: list.limit,
    offset: list.offset,
  }
  const events = useDdosEvents(params)
  const columns = useEventColumns()

  return (
    <section aria-labelledby="ddos-events">
      <SectionHeader
        title={<span id="ddos-events">{t('events.title')}</span>}
        description={t('events.description')}
      />
      <EventFilters
        values={{ status, ip, assetId, integrationId, range }}
        providers={providers}
        onStatus={(s) => list.setFilter('status', s)}
        onIp={(v) => list.setFilter('ip', v)}
        onAsset={(id) => list.setFilter('asset_id', id)}
        onIntegration={(id) => list.setFilter('integration_id', id)}
        onRange={setRange}
      />
      <DataTable<DDoSEvent>
        caption={t('events.title')}
        columns={columns}
        rows={events.data?.items}
        getRowId={(e) => e.id}
        loading={events.isFetching}
        error={events.isError && !events.data ? events.error : undefined}
        onRetry={() => void events.refetch()}
        onRowClick={onOpen}
        rowClassName={(e) =>
          e.id === selectedId
            ? 'bg-accent-soft hover:bg-accent-soft'
            : e.status === 'active'
              ? 'bg-down-soft/50'
              : undefined
        }
        pagination={{
          total: events.data?.total ?? 0,
          limit: list.limit,
          offset: list.offset,
          onOffsetChange: list.setOffset,
          onLimitChange: list.setLimit,
        }}
        empty={
          list.isFiltered ? (
            <EmptyState
              size="compact"
              icon={<SearchX />}
              title={t('events.noMatch')}
              description={t('events.noMatchHint')}
              action={
                <Button size="sm" onClick={list.clearFilters}>
                  {t('common:filters.clearAll')}
                </Button>
              }
            />
          ) : (
            <EmptyState
              size="compact"
              icon={<ShieldCheck />}
              title={t('events.empty')}
              description={t('events.emptyHint')}
            />
          )
        }
      />
    </section>
  )
}
