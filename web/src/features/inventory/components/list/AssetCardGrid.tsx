import type { ReactNode } from 'react'

import type { Asset } from '@/api/types'
import { Pagination, type PaginationProps } from '@/components/data/Pagination'
import { ErrorState } from '@/components/ui/ErrorState'
import { Skeleton } from '@/components/ui/Skeleton'
import { cn } from '@/lib/cn'

import { AssetCard } from './AssetCard'

const GRID = 'grid grid-cols-1 gap-3 sm:grid-cols-2 xl:grid-cols-3 2xl:grid-cols-4'

export interface AssetCardGridProps {
  rows: readonly Asset[] | undefined
  loading: boolean
  refreshing: boolean
  error: unknown
  onRetry: () => void
  pagination: PaginationProps
  onTagClick: (tag: string) => void
  empty: ReactNode
}

/** Card presentation of an asset list, with the same states as the table. */
export function AssetCardGrid({
  rows,
  loading,
  refreshing,
  error,
  onRetry,
  pagination,
  onTagClick,
  empty,
}: AssetCardGridProps) {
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
        {Array.from({ length: 8 }, (_, i) => (
          <div key={i} className="flex h-56 flex-col gap-3 panel p-4">
            <div className="flex items-center gap-3">
              <Skeleton className="size-8 rounded-md" />
              <div className="flex flex-1 flex-col gap-1.5">
                <Skeleton className="h-3.5 w-2/3" />
                <Skeleton className="h-2.5 w-1/3" />
              </div>
            </div>
            <Skeleton className="h-3 w-1/2" />
            <Skeleton className="h-3 w-3/4" />
            <Skeleton className="mt-auto h-8 w-full" />
          </div>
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
        {rows.map((asset) => (
          <AssetCard key={asset.id} asset={asset} onTagClick={onTagClick} />
        ))}
      </div>
      <div className="panel px-3 py-2">
        <Pagination {...pagination} />
      </div>
    </div>
  )
}
