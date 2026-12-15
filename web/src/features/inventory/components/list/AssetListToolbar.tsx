import { FilterX, MapPin, Tag } from 'lucide-react'
import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import type { AssetStatus, Source } from '@/api/types'
import { FilterChips } from '@/components/data/FilterChips'
import { SearchInput } from '@/components/data/SearchInput'
import { StatusDot } from '@/components/data/StatusDot'
import type { ListParamsState } from '@/components/data/useListParams'
import { Button } from '@/components/ui/Button'
import { Combobox, type ComboboxOption } from '@/components/ui/Combobox'
import { Select } from '@/components/ui/Select'
import { Toolbar, ToolbarGroup, ToolbarSpacer } from '@/components/ui/Toolbar'
import { ASSET_STATUSES } from '@/lib/status'

import { useAssetTags, useLocations } from '../../api'
import { parseSource, parseStatus, type ListFilterKey } from '../../lib/assetFilters'
import { SOURCES, type KindSection } from '../../lib/kinds'
import type { ListView } from '../../lib/viewMode'

import { ViewToggle } from './ViewToggle'

const ALL = 'all'

export interface AssetListToolbarProps {
  section: KindSection
  list: ListParamsState<ListFilterKey>
  view: ListView
  views: readonly ListView[]
  onViewChange: (view: ListView) => void
}

/** Search, filters (status, location, tag, source) and view switch of an asset list. */
export function AssetListToolbar({
  section,
  list,
  view,
  views,
  onViewChange,
}: AssetListToolbarProps) {
  const { t } = useTranslation('inventory')
  const locations = useLocations({ limit: 200 })
  const tags = useAssetTags()
  const status = parseStatus(list.filters.status)
  const source = parseSource(list.filters.source)
  // The tree is grouped by location and filtered locally: tag/source do not apply.
  const treeView = view === 'tree'

  const locationOptions = useMemo<ComboboxOption[]>(
    () =>
      (locations.data?.items ?? []).map((l) => ({
        value: l.id,
        label: l.name,
        description: [t(`common:locationKind.${l.kind}`), l.city].filter(Boolean).join(' · '),
        icon: <MapPin />,
      })),
    [locations.data, t],
  )
  const tagOptions = useMemo<ComboboxOption[]>(
    () =>
      (tags.data ?? []).map((tag) => ({
        value: tag.tag,
        label: tag.tag,
        description: t('filters.tagCount', { count: tag.count }),
        icon: <Tag />,
      })),
    [tags.data, t],
  )
  const statusOptions = useMemo(
    () =>
      ASSET_STATUSES.map((s) => ({
        value: s,
        label: t(`common:status.asset.${s}`),
        icon: <StatusDot status={s} size="sm" pulse={false} />,
      })),
    [t],
  )

  return (
    <div className="flex flex-col gap-1 pb-3">
      <Toolbar className="pb-1" aria-label={t('filters.label')}>
        <ToolbarGroup className="w-full sm:w-auto">
          <SearchInput
            value={list.q}
            onChange={list.setQ}
            placeholder={t(`${section}.search`)}
            slashShortcut
            className="sm:w-72"
          />
        </ToolbarGroup>
        <ToolbarGroup>
          <Combobox
            value={list.filters.location_id ?? null}
            onChange={(v) => list.setFilter('location_id', v)}
            options={locationOptions}
            loading={locations.isFetching}
            placeholder={t('filters.anyLocation')}
            searchPlaceholder={t('filters.searchLocations')}
            emptyText={t('filters.noLocations')}
            aria-label={t('filters.location')}
            clearable
            className="w-44"
          />
          {treeView ? null : (
            <>
              <Combobox
                value={list.filters.tag ?? null}
                onChange={(v) => list.setFilter('tag', v)}
                options={tagOptions}
                loading={tags.isFetching}
                placeholder={t('filters.anyTag')}
                searchPlaceholder={t('filters.searchTags')}
                emptyText={t('filters.noTags')}
                aria-label={t('filters.tag')}
                clearable
                className="w-40"
              />
              <Select<Source | typeof ALL>
                value={source ?? ALL}
                onValueChange={(v) => list.setFilter('source', v === ALL ? null : v)}
                aria-label={t('filters.source')}
                className="w-36"
                options={[
                  { value: ALL, label: t('filters.anySource') },
                  ...SOURCES.map((s) => ({ value: s, label: t(`source.${s}`) })),
                ]}
              />
            </>
          )}
        </ToolbarGroup>
        <ToolbarSpacer />
        <ViewToggle value={view} onChange={onViewChange} views={views} />
      </Toolbar>
      <div className="flex flex-wrap items-center gap-2">
        <FilterChips<AssetStatus>
          label={t('filters.status')}
          value={status}
          onChange={(v) => list.setFilter('status', v)}
          options={statusOptions}
        />
        {list.isFiltered ? (
          <Button variant="ghost" size="sm" icon={<FilterX />} onClick={list.clearFilters}>
            {t('common:filters.clearAll')}
          </Button>
        ) : null}
      </div>
    </div>
  )
}
