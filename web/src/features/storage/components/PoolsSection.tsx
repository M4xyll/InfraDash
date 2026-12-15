import { Database, Plus } from 'lucide-react'
import { useCallback, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import type { PoolListParams, PoolType, Source, StoragePool } from '@/api/types'
import { FilterChips } from '@/components/data/FilterChips'
import { SearchInput } from '@/components/data/SearchInput'
import { useListParams } from '@/components/data/useListParams'
import { Button } from '@/components/ui/Button'
import { EmptyState } from '@/components/ui/EmptyState'
import { SectionHeader } from '@/components/ui/SectionHeader'
import { Select } from '@/components/ui/Select'
import { Toolbar, ToolbarGroup } from '@/components/ui/Toolbar'

import { usePoolList } from '../api'
import { POOL_TYPES, SOURCES } from '../lib/poolTypes'
import { DeletePoolDialog } from './DeletePoolDialog'
import { PoolsTable } from './PoolsTable'

const ALL = 'all'
const FILTER_KEYS = ['type', 'source'] as const

export interface PoolsSectionProps {
  canWrite: boolean
  onCreate: () => void
  onEdit: (pool: StoragePool) => void
}

/** Pool list with search, type and source filters (all in the URL). */
export function PoolsSection({ canWrite, onCreate, onEdit }: PoolsSectionProps) {
  const { t } = useTranslation('storage')
  const list = useListParams({ filters: FILTER_KEYS })
  const type = list.filters.type as PoolType | undefined
  const source = list.filters.source as Source | undefined
  const params = useMemo<PoolListParams>(
    () => ({ q: list.q || undefined, type, source, limit: list.limit, offset: list.offset }),
    [list.q, type, source, list.limit, list.offset],
  )
  const query = usePoolList(params)
  const [deleting, setDeleting] = useState<{ open: boolean; pool: StoragePool | null }>({
    open: false,
    pool: null,
  })
  const onDelete = useCallback((pool: StoragePool) => setDeleting({ open: true, pool }), [])

  const typeOptions = useMemo(
    () => [
      { value: ALL, label: t('pools.allTypes') },
      ...POOL_TYPES.map((p) => ({ value: p, label: t(`types.${p}`) })),
    ],
    [t],
  )

  const empty = list.isFiltered ? (
    <EmptyState
      size="compact"
      icon={<Database />}
      title={t('pools.empty.filtered')}
      action={
        <Button size="sm" onClick={list.clearFilters}>
          {t('common:filters.clearAll')}
        </Button>
      }
    />
  ) : (
    <EmptyState
      icon={<Database />}
      title={t('pools.empty.title')}
      description={t('pools.empty.description')}
      action={
        canWrite ? (
          <Button variant="primary" icon={<Plus />} onClick={onCreate}>
            {t('pools.add')}
          </Button>
        ) : undefined
      }
    />
  )

  return (
    <section aria-labelledby="storage-pools-title">
      <SectionHeader title={<span id="storage-pools-title">{t('pools.title')}</span>} />
      <Toolbar aria-label={t('pools.toolbar')}>
        <ToolbarGroup>
          <SearchInput
            value={list.q}
            onChange={list.setQ}
            placeholder={t('pools.search')}
            slashShortcut
          />
          <Select
            value={type ?? ALL}
            onValueChange={(v) => list.setFilter('type', v === ALL ? null : v)}
            options={typeOptions}
            size="sm"
            className="w-40"
            aria-label={t('pools.typeFilter')}
          />
          <FilterChips
            label={t('pools.sourceFilter')}
            value={source ?? null}
            onChange={(v) => list.setFilter('source', v)}
            options={SOURCES.map((s) => ({ value: s, label: t(`source.${s}`) }))}
          />
        </ToolbarGroup>
      </Toolbar>
      <PoolsTable
        rows={query.data?.items}
        loading={query.isFetching}
        error={query.error}
        onRetry={() => void query.refetch()}
        canWrite={canWrite}
        onEdit={onEdit}
        onDelete={onDelete}
        empty={empty}
        pagination={{
          total: query.data?.total ?? 0,
          limit: list.limit,
          offset: list.offset,
          onOffsetChange: list.setOffset,
          onLimitChange: list.setLimit,
        }}
      />
      <DeletePoolDialog
        pool={deleting.pool}
        open={deleting.open}
        onOpenChange={(open) => setDeleting((d) => ({ ...d, open }))}
      />
    </section>
  )
}
