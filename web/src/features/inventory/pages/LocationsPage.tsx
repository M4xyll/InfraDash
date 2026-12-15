import { MapPin, Plus } from 'lucide-react'
import { useCallback, useState } from 'react'
import { useTranslation } from 'react-i18next'

import type { Location } from '@/api/types'
import { SearchInput } from '@/components/data/SearchInput'
import { useListParams } from '@/components/data/useListParams'
import { Button } from '@/components/ui/Button'
import { EmptyState } from '@/components/ui/EmptyState'
import { PageHeader } from '@/components/ui/PageHeader'
import { Toolbar, ToolbarSpacer } from '@/components/ui/Toolbar'
import { usePermission } from '@/lib/hooks/usePermission'
import { PERMISSIONS } from '@/lib/permissions'

import { useLocations } from '../api'
import { ViewToggle } from '../components/list/ViewToggle'
import { DeleteLocationDialog } from '../components/locations/DeleteLocationDialog'
import { LocationFormSheet } from '../components/locations/LocationFormSheet'
import { LocationGrid } from '../components/locations/LocationGrid'
import { LocationTable } from '../components/locations/LocationTable'
import { useCreateParam } from '../hooks/useCreateParam'
import { useUrlParam } from '../hooks/useUrlParam'

type LocationView = 'cards' | 'table'
const VIEWS: readonly LocationView[] = ['cards', 'table']
const parseView = (raw: string | null): LocationView => (raw === 'table' ? 'table' : 'cards')

/** /locations: datacenters, offices and homelabs, as cards or a table. */
export function LocationsPage() {
  const { t } = useTranslation('inventory')
  const list = useListParams({ defaultLimit: 48 })
  const [view, setView] = useUrlParam<LocationView>('view', parseView, 'cards')
  const [createParam, setCreateParam] = useCreateParam()
  const canWrite = usePermission(PERMISSIONS.assetsWrite)
  const [editing, setEditing] = useState<Location | null>(null)
  const [editOpen, setEditOpen] = useState(false)
  const [deleting, setDeleting] = useState<Location | null>(null)
  const [deleteOpen, setDeleteOpen] = useState(false)
  const query = useLocations({
    q: list.q || undefined,
    limit: list.limit,
    offset: list.offset,
  })

  const openCreate = useCallback(() => setCreateParam(true), [setCreateParam])
  const onEdit = useCallback((location: Location) => {
    setEditing(location)
    setEditOpen(true)
  }, [])
  const onDelete = useCallback((location: Location) => {
    setDeleting(location)
    setDeleteOpen(true)
  }, [])

  // `editing` outlives the sheet so its title does not flip during the exit animation;
  // a create request (button or ?create=1) always starts blank.
  if (createParam && !editOpen && editing !== null) setEditing(null)
  const sheetOpen = canWrite && (editOpen || createParam)
  const pagination = {
    total: query.data?.total ?? 0,
    limit: list.limit,
    offset: list.offset,
    onOffsetChange: list.setOffset,
  }
  const empty = list.q ? (
    <EmptyState
      size="compact"
      icon={<MapPin />}
      title={t('locations.emptyFiltered')}
      action={
        <Button size="sm" onClick={list.clearFilters}>
          {t('common:filters.clearAll')}
        </Button>
      }
    />
  ) : (
    <EmptyState
      icon={<MapPin />}
      title={t('locations.emptyTitle')}
      description={t('locations.emptyDescription')}
      action={
        canWrite ? (
          <Button variant="primary" size="sm" icon={<Plus />} onClick={openCreate}>
            {t('locations.add')}
          </Button>
        ) : null
      }
    />
  )
  const shared = {
    rows: query.data?.items,
    error: query.error,
    onRetry: () => void query.refetch(),
    pagination,
    canWrite,
    onEdit,
    onDelete,
    empty,
  }

  return (
    <>
      <PageHeader
        title={t('locations.title')}
        description={t('locations.description')}
        actions={
          canWrite ? (
            <Button variant="primary" icon={<Plus />} onClick={openCreate}>
              {t('locations.add')}
            </Button>
          ) : null
        }
      />
      <Toolbar aria-label={t('filters.label')}>
        <SearchInput
          value={list.q}
          onChange={list.setQ}
          placeholder={t('locations.search')}
          slashShortcut
          className="sm:w-72"
        />
        <ToolbarSpacer />
        <ViewToggle value={view} onChange={(v) => setView(v as LocationView)} views={VIEWS} />
      </Toolbar>
      {view === 'table' ? (
        <LocationTable {...shared} loading={query.isPending || query.isPlaceholderData} />
      ) : (
        <LocationGrid {...shared} loading={query.isPending} refreshing={query.isPlaceholderData} />
      )}
      {canWrite ? (
        <>
          <LocationFormSheet
            open={sheetOpen}
            onOpenChange={(open) => {
              if (open) return
              setEditOpen(false)
              setCreateParam(false)
            }}
            location={editing}
          />
          <DeleteLocationDialog
            location={deleting}
            open={deleteOpen}
            onOpenChange={setDeleteOpen}
          />
        </>
      ) : null}
    </>
  )
}
