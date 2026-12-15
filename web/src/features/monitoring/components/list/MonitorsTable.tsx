import type { UseQueryResult } from '@tanstack/react-query'
import { Activity, Plus, SearchX } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import type { List, Monitor } from '@/api/types'
import { DataTable } from '@/components/data/DataTable'
import type { ListParamsState } from '@/components/data/useListParams'
import { Button } from '@/components/ui/Button'
import { EmptyState } from '@/components/ui/EmptyState'

import { useMonitorColumns } from './useMonitorColumns'

export interface MonitorsTableProps {
  query: UseQueryResult<List<Monitor>>
  list: Pick<
    ListParamsState<string>,
    'limit' | 'offset' | 'setOffset' | 'setLimit' | 'isFiltered' | 'clearFilters'
  >
  canWrite: boolean
  onCreate: () => void
  onEdit: (monitor: Monitor) => void
  onDelete: (monitor: Monitor) => void
  onOpen: (monitor: Monitor) => void
}

/**
 * Monitors of the current page. The API has no sort parameter, so headers
 * sort the loaded page client-side (pages hold up to 50 monitors).
 */
export function MonitorsTable({
  query,
  list,
  canWrite,
  onCreate,
  onEdit,
  onDelete,
  onOpen,
}: MonitorsTableProps) {
  const { t } = useTranslation('monitoring')
  const columns = useMonitorColumns({ canWrite, onEdit, onDelete })
  return (
    <DataTable<Monitor>
      caption={t('monitors.listTitle')}
      columns={columns}
      rows={query.data?.items}
      getRowId={(m) => m.id}
      loading={query.isFetching}
      error={query.isError && !query.data ? query.error : undefined}
      onRetry={() => void query.refetch()}
      clientSort
      onRowClick={onOpen}
      rowClassName={(m) => (m.enabled ? undefined : 'opacity-60')}
      pagination={{
        total: query.data?.total ?? 0,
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
            title={t('monitors.noMatch')}
            description={t('monitors.noMatchHint')}
            action={
              <Button size="sm" onClick={list.clearFilters}>
                {t('common:filters.clearAll')}
              </Button>
            }
          />
        ) : (
          <EmptyState
            size="compact"
            icon={<Activity />}
            title={t('monitors.empty')}
            description={t('monitors.emptyHint')}
            action={
              canWrite ? (
                <Button size="sm" variant="primary" icon={<Plus />} onClick={onCreate}>
                  {t('actions.add')}
                </Button>
              ) : null
            }
          />
        )
      }
    />
  )
}
