import type { ReactNode } from 'react'
import { useNavigate } from 'react-router'

import type { Asset, AssetKind } from '@/api/types'
import { DataTable } from '@/components/data/DataTable'
import type { PaginationProps } from '@/components/data/Pagination'

import { useAssetColumns } from './useAssetColumns'

export interface AssetTableProps {
  kind: AssetKind
  caption: string
  rows: readonly Asset[] | undefined
  loading: boolean
  error: unknown
  onRetry: () => void
  sort: string | undefined
  onSortChange: (sort: string) => void
  pagination: PaginationProps
  onTagClick: (tag: string) => void
  empty: ReactNode
}

/** Server-sorted, paginated asset table; a row opens the asset. */
export function AssetTable({
  kind,
  caption,
  rows,
  loading,
  error,
  onRetry,
  sort,
  onSortChange,
  pagination,
  onTagClick,
  empty,
}: AssetTableProps) {
  const navigate = useNavigate()
  const columns = useAssetColumns({ kind, onTagClick })
  return (
    <DataTable<Asset>
      caption={caption}
      columns={columns}
      rows={rows}
      getRowId={(a) => a.id}
      loading={loading}
      error={error}
      onRetry={onRetry}
      sort={sort}
      onSortChange={onSortChange}
      onRowClick={(a) => void navigate(`/assets/${a.id}`)}
      rowClassName={(a) => (a.status === 'down' ? 'bg-down-soft/40' : undefined)}
      pagination={pagination}
      empty={empty}
      skeletonRows={8}
    />
  )
}
