import { useMemo, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { useNavigate } from 'react-router'

import type { Location } from '@/api/types'
import { DataTable, type DataTableColumn } from '@/components/data/DataTable'
import type { PaginationProps } from '@/components/data/Pagination'
import { Num } from '@/components/data/Units'
import { EMPTY_VALUE } from '@/lib/format'

import { countryName } from '../../lib/format'
import { CountryFlag } from '../shared/CountryFlag'

import { LocationIcon } from './LocationIcon'
import { LocationMenu } from './LocationMenu'

export interface LocationTableProps {
  rows: readonly Location[] | undefined
  loading: boolean
  error: unknown
  onRetry: () => void
  pagination: PaginationProps
  canWrite: boolean
  onEdit: (location: Location) => void
  onDelete: (location: Location) => void
  empty: ReactNode
}

/** Table presentation of the locations; a row opens the servers of the location. */
export function LocationTable({
  rows,
  loading,
  error,
  onRetry,
  pagination,
  canWrite,
  onEdit,
  onDelete,
  empty,
}: LocationTableProps) {
  const { t } = useTranslation('inventory')
  const navigate = useNavigate()
  const columns = useMemo<DataTableColumn<Location>[]>(() => {
    const list: DataTableColumn<Location>[] = [
      {
        id: 'name',
        header: t('columns.name'),
        cell: (l) => (
          <span className="flex min-w-0 items-center gap-2.5">
            <LocationIcon kind={l.kind} size="sm" />
            <span className="truncate font-medium text-fg">{l.name}</span>
          </span>
        ),
      },
      {
        id: 'kind',
        header: t('columns.kind'),
        hideBelow: 'md',
        cell: (l) => <span className="text-fg-muted">{t(`common:locationKind.${l.kind}`)}</span>,
      },
      {
        id: 'provider',
        header: t('locations.provider'),
        hideBelow: 'lg',
        cell: (l) => <span className="text-fg-muted">{l.provider || EMPTY_VALUE}</span>,
      },
      {
        id: 'place',
        header: t('locations.place'),
        hideBelow: 'sm',
        cell: (l) => (
          <span className="flex items-center gap-1.5 text-fg-muted">
            <CountryFlag code={l.country_code} />
            {[l.city, l.country_code ? countryName(l.country_code) : '']
              .filter(Boolean)
              .join(', ') || EMPTY_VALUE}
          </span>
        ),
      },
      {
        id: 'assets',
        header: t('locations.assetsColumn'),
        align: 'right',
        cell: (l) => <Num value={l.asset_count} />,
      },
    ]
    if (canWrite) {
      list.push({
        id: 'actions',
        header: <span className="sr-only">{t('locations.actions')}</span>,
        width: '3rem',
        align: 'right',
        cell: (l) => <LocationMenu location={l} onEdit={onEdit} onDelete={onDelete} />,
      })
    }
    return list
  }, [t, canWrite, onEdit, onDelete])
  return (
    <DataTable<Location>
      caption={t('locations.title')}
      columns={columns}
      rows={rows}
      getRowId={(l) => l.id}
      loading={loading}
      error={error}
      onRetry={onRetry}
      onRowClick={(l) => void navigate(`/servers?location_id=${l.id}`)}
      pagination={pagination}
      empty={empty}
    />
  )
}
