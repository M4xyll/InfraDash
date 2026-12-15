import { Plus } from 'lucide-react'
import { useCallback, useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import type { AssetKind } from '@/api/types'
import { useListParams } from '@/components/data/useListParams'
import { Button } from '@/components/ui/Button'
import { PageHeader } from '@/components/ui/PageHeader'
import { usePermission } from '@/lib/hooks/usePermission'
import { PERMISSIONS } from '@/lib/permissions'

import { useAssetList } from '../../api'
import { useCreateParam } from '../../hooks/useCreateParam'
import { useListView } from '../../hooks/useListView'
import {
  LIST_FILTERS,
  parseStatus,
  toAssetListParams,
  type ListFilterKey,
} from '../../lib/assetFilters'
import { KIND_SECTION } from '../../lib/kinds'
import { VIEWS_BY_KIND } from '../../lib/viewMode'
import { AssetFormSheet } from '../form/AssetFormSheet'

import { AssetCardGrid } from './AssetCardGrid'
import { AssetListToolbar } from './AssetListToolbar'
import { AssetTable } from './AssetTable'
import { AssetTreeView } from './AssetTreeView'
import { ListEmptyState } from './ListEmptyState'

/**
 * List page of one asset kind (/servers, /vms, /containers): URL-backed
 * search, filters, sort and pagination; table, cards or tree; create sheet
 * reachable through `?create=1`.
 */
export function AssetListPage({ kind }: { kind: AssetKind }) {
  const { t } = useTranslation('inventory')
  const section = KIND_SECTION[kind]
  const list = useListParams<ListFilterKey>({ defaultSort: 'name', filters: LIST_FILTERS })
  const [view, setView] = useListView(kind)
  const [createParam, setCreateOpen] = useCreateParam()
  const canWrite = usePermission(PERMISSIONS.assetsWrite)
  const createOpen = createParam && canWrite

  const params = useMemo(
    () =>
      toAssetListParams(kind, {
        q: list.q,
        sort: list.sort,
        limit: list.limit,
        offset: list.offset,
        filters: list.filters,
      }),
    [kind, list.q, list.sort, list.limit, list.offset, list.filters],
  )
  const query = useAssetList(params, { enabled: view !== 'tree' })
  const { setFilter, clearFilters } = list
  const onTagClick = useCallback((tag: string) => setFilter('tag', tag), [setFilter])
  const openCreate = useCallback(() => setCreateOpen(true), [setCreateOpen])

  const pagination = {
    total: query.data?.total ?? 0,
    limit: list.limit,
    offset: list.offset,
    onOffsetChange: list.setOffset,
    onLimitChange: list.setLimit,
  }
  // Filter changes keep the previous page visible (placeholder data) with a progress bar.
  const loading = query.isPending || query.isPlaceholderData
  const empty = (
    <ListEmptyState
      kind={kind}
      filtered={list.isFiltered}
      onClearFilters={clearFilters}
      onCreate={openCreate}
      size="compact"
    />
  )

  return (
    <>
      <PageHeader
        title={t(`${section}.title`)}
        description={t(`${section}.description`)}
        actions={
          canWrite ? (
            <Button variant="primary" icon={<Plus />} onClick={openCreate}>
              {t(`${section}.add`)}
            </Button>
          ) : null
        }
      />
      <AssetListToolbar
        section={section}
        list={list}
        view={view}
        views={VIEWS_BY_KIND[kind]}
        onViewChange={setView}
      />
      {view === 'tree' ? (
        <AssetTreeView
          q={list.q}
          status={parseStatus(list.filters.status)}
          locationId={list.filters.location_id ?? null}
          onClearFilters={clearFilters}
        />
      ) : view === 'cards' ? (
        <AssetCardGrid
          rows={query.data?.items}
          loading={query.isPending}
          refreshing={query.isPlaceholderData}
          error={query.error}
          onRetry={() => void query.refetch()}
          pagination={pagination}
          onTagClick={onTagClick}
          empty={empty}
        />
      ) : (
        <AssetTable
          kind={kind}
          caption={t(`${section}.title`)}
          rows={query.data?.items}
          loading={loading}
          error={query.error}
          onRetry={() => void query.refetch()}
          sort={list.sort}
          onSortChange={list.setSort}
          pagination={pagination}
          onTagClick={onTagClick}
          empty={empty}
        />
      )}
      {canWrite ? (
        <AssetFormSheet
          open={createOpen}
          onOpenChange={setCreateOpen}
          mode={{ type: 'create', kind }}
        />
      ) : null}
    </>
  )
}
