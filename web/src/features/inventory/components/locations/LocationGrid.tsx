import type { ReactNode } from 'react'

import type { Location } from '@/api/types'
import { Pagination, type PaginationProps } from '@/components/data/Pagination'
import { ErrorState } from '@/components/ui/ErrorState'
import { Skeleton } from '@/components/ui/Skeleton'
import { cn } from '@/lib/cn'

import { LocationCard } from './LocationCard'

const GRID = 'grid grid-cols-1 gap-3 sm:grid-cols-2 xl:grid-cols-3 2xl:grid-cols-4'

/** Cards presentation of the locations with loading, error and empty states. */
export function LocationGrid({
  rows,
  loading,
  refreshing,
  error,
  onRetry,
  pagination,
  canWrite,
  onEdit,
  onDelete,
  empty,
}: {
  rows: readonly Location[] | undefined
  loading: boolean
  refreshing: boolean
  error: unknown
  onRetry: () => void
  pagination: PaginationProps
  canWrite: boolean
  onEdit: (location: Location) => void
  onDelete: (location: Location) => void
  empty: ReactNode
}) {
  if (error) {
    return (
      <div className="panel">
        <ErrorState error={error} onRetry={onRetry} size="compact" />
      </div>
    )
  }
  if (loading && !rows) {
    return (
      <div className={GRID} aria-busy>
        {Array.from({ length: 6 }, (_, i) => (
          <Skeleton key={i} className="h-44 rounded-lg" />
        ))}
      </div>
    )
  }
  if (!rows || rows.length === 0) return <div className="panel">{empty}</div>
  return (
    <div className="flex flex-col gap-3">
      <div
        className={cn(GRID, 'transition-opacity duration-150', refreshing && 'opacity-70')}
        aria-busy={refreshing || undefined}
      >
        {rows.map((location) => (
          <LocationCard
            key={location.id}
            location={location}
            canWrite={canWrite}
            onEdit={onEdit}
            onDelete={onDelete}
          />
        ))}
      </div>
      {pagination.total > pagination.limit ? (
        <div className="panel px-3 py-2">
          <Pagination {...pagination} />
        </div>
      ) : null}
    </div>
  )
}
