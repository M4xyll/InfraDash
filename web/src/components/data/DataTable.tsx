import { ArrowDown, ArrowUp, ChevronsUpDown } from 'lucide-react'
import { useMemo, useState, type KeyboardEvent, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { Checkbox } from '@/components/ui/Checkbox'
import { ErrorState } from '@/components/ui/ErrorState'
import { Skeleton } from '@/components/ui/Skeleton'
import { cn } from '@/lib/cn'

import { Pagination, type PaginationProps } from './Pagination'
import { compareValues, nextSort, parseSort } from './tableSort'

export interface DataTableColumn<T> {
  id: string
  header: ReactNode
  cell: (row: T, index: number) => ReactNode
  /** Server-side sort key (sent as `sort=key` / `sort=-key`). */
  sortKey?: string
  /** Client-side sort accessor (used when `clientSort` is on). */
  sortValue?: (row: T) => string | number | boolean | null | undefined
  align?: 'left' | 'right' | 'center'
  /** CSS width (e.g. '30%', '8rem'). */
  width?: string
  className?: string
  headerClassName?: string
  /** Hide this column below a breakpoint. */
  hideBelow?: 'sm' | 'md' | 'lg' | 'xl'
}

export interface DataTableSelection {
  selected: ReadonlySet<string>
  onChange: (selected: Set<string>) => void
}

export interface DataTableProps<T> {
  columns: readonly DataTableColumn<T>[]
  rows: readonly T[] | undefined
  getRowId: (row: T) => string
  /** Accessible table name (rendered as a visually hidden caption). */
  caption: string
  loading?: boolean
  /** Shows an ErrorState instead of rows. */
  error?: unknown
  onRetry?: () => void
  /** Server-side sort value ('name' or '-name'). */
  sort?: string
  onSortChange?: (sort: string) => void
  /** Sort rows locally with each column's `sortValue`. */
  clientSort?: boolean
  defaultClientSort?: string
  onRowClick?: (row: T) => void
  selection?: DataTableSelection
  /** Rendered when there are no rows (use <EmptyState size="compact" />). */
  empty?: ReactNode
  pagination?: PaginationProps
  /** Scroll inside the table with a sticky header (e.g. '32rem'). */
  maxHeight?: string
  skeletonRows?: number
  density?: 'compact' | 'comfortable'
  rowClassName?: (row: T) => string | undefined
  className?: string
}

const hideClasses = {
  sm: 'max-sm:hidden',
  md: 'max-md:hidden',
  lg: 'max-lg:hidden',
  xl: 'max-xl:hidden',
} as const

const alignClasses = { left: 'text-left', right: 'text-right', center: 'text-center' } as const

/**
 * Data table: server or client sorting, row click, selection, skeleton
 * rows, empty/error states and limit/offset pagination.
 */
export function DataTable<T>({
  columns,
  rows,
  getRowId,
  caption,
  loading,
  error,
  onRetry,
  sort,
  onSortChange,
  clientSort,
  defaultClientSort,
  onRowClick,
  selection,
  empty,
  pagination,
  maxHeight,
  skeletonRows = 6,
  density = 'comfortable',
  rowClassName,
  className,
}: DataTableProps<T>) {
  const { t } = useTranslation()
  const [localSort, setLocalSort] = useState<string | undefined>(defaultClientSort)
  const activeSort = clientSort ? localSort : sort
  const parsed = parseSort(activeSort)

  const displayRows = useMemo(() => {
    if (!rows || !clientSort || !parsed) return rows
    const column = columns.find((c) => (c.sortKey ?? c.id) === parsed.key)
    if (!column?.sortValue) return rows
    const accessor = column.sortValue
    return [...rows].sort((a, b) => compareValues(accessor(a), accessor(b), parsed.desc))
  }, [rows, clientSort, parsed, columns])

  const sortable = (c: DataTableColumn<T>) =>
    clientSort ? Boolean(c.sortValue) : Boolean(c.sortKey && onSortChange)
  const changeSort = (c: DataTableColumn<T>) => {
    const key = c.sortKey ?? c.id
    const next = nextSort(activeSort, key)
    if (clientSort) setLocalSort(next)
    else onSortChange?.(next)
  }

  const ids = displayRows?.map(getRowId) ?? []
  const selectedCount = selection ? ids.filter((id) => selection.selected.has(id)).length : 0
  const allSelected = ids.length > 0 && selectedCount === ids.length
  const someSelected = selectedCount > 0 && !allSelected
  const toggleAll = () => {
    if (!selection) return
    const next = new Set(selection.selected)
    if (allSelected) ids.forEach((id) => next.delete(id))
    else ids.forEach((id) => next.add(id))
    selection.onChange(next)
  }
  const toggleOne = (id: string) => {
    if (!selection) return
    const next = new Set(selection.selected)
    if (next.has(id)) next.delete(id)
    else next.add(id)
    selection.onChange(next)
  }

  const cellPad = density === 'compact' ? 'px-3 py-1.5' : 'px-3 py-2.5'
  const showSkeleton = loading && !displayRows
  const refreshing = loading && Boolean(displayRows)
  const colCount = columns.length + (selection ? 1 : 0)

  return (
    <div className={cn('flex min-w-0 flex-col overflow-hidden panel', className)}>
      <div
        className="relative overflow-x-auto"
        style={maxHeight ? { maxHeight, overflowY: 'auto' } : undefined}
      >
        {refreshing ? (
          <div aria-hidden className="absolute inset-x-0 top-0 z-raised h-px overflow-hidden">
            <div className="h-full w-1/3 animate-[shimmer_1.2s_linear_infinite] bg-accent" />
          </div>
        ) : null}
        <table className="w-full border-collapse text-sm" aria-busy={loading || undefined}>
          <caption className="sr-only">{caption}</caption>
          <thead className={cn(maxHeight && 'sticky top-0 z-raised')}>
            <tr className="border-b border-line bg-surface-2/70 backdrop-blur-sm">
              {selection ? (
                <th scope="col" className="w-10 px-3 py-2">
                  <Checkbox
                    aria-label={t('common:table.selectAll')}
                    checked={allSelected ? true : someSelected ? 'indeterminate' : false}
                    onCheckedChange={toggleAll}
                    disabled={ids.length === 0}
                  />
                </th>
              ) : null}
              {columns.map((c) => {
                const key = c.sortKey ?? c.id
                const isSorted = parsed?.key === key
                const ariaSort = isSorted ? (parsed.desc ? 'descending' : 'ascending') : undefined
                return (
                  <th
                    key={c.id}
                    scope="col"
                    aria-sort={sortable(c) ? (ariaSort ?? 'none') : undefined}
                    style={c.width ? { width: c.width } : undefined}
                    className={cn(
                      'h-9 px-3 text-xs font-medium whitespace-nowrap text-fg-subtle',
                      alignClasses[c.align ?? 'left'],
                      c.hideBelow && hideClasses[c.hideBelow],
                      c.headerClassName,
                    )}
                  >
                    {sortable(c) ? (
                      <button
                        type="button"
                        onClick={() => changeSort(c)}
                        className={cn(
                          'group inline-flex items-center gap-1 rounded-xs transition-colors hover:text-fg',
                          isSorted && 'text-fg',
                          c.align === 'right' && 'flex-row-reverse',
                        )}
                      >
                        {c.header}
                        {isSorted ? (
                          parsed.desc ? (
                            <ArrowDown className="size-3" aria-hidden />
                          ) : (
                            <ArrowUp className="size-3" aria-hidden />
                          )
                        ) : (
                          <ChevronsUpDown
                            className="size-3 opacity-0 transition-opacity group-hover:opacity-60"
                            aria-hidden
                          />
                        )}
                      </button>
                    ) : (
                      c.header
                    )}
                  </th>
                )
              })}
            </tr>
          </thead>
          <tbody>
            {error ? (
              <tr>
                <td colSpan={colCount}>
                  <ErrorState error={error} onRetry={onRetry} size="compact" />
                </td>
              </tr>
            ) : showSkeleton ? (
              Array.from({ length: skeletonRows }, (_, i) => (
                <tr key={i} className="border-b border-line-subtle last:border-0">
                  {selection ? (
                    <td className={cellPad}>
                      <Skeleton className="size-4" />
                    </td>
                  ) : null}
                  {columns.map((c, ci) => (
                    <td key={c.id} className={cn(cellPad, c.hideBelow && hideClasses[c.hideBelow])}>
                      <Skeleton
                        className="h-3.5"
                        style={{ width: `${ci === 0 ? 70 : 40 + ((i * 7 + ci * 13) % 40)}%` }}
                      />
                    </td>
                  ))}
                </tr>
              ))
            ) : displayRows && displayRows.length === 0 ? (
              <tr>
                <td colSpan={colCount}>{empty ?? <DefaultEmpty />}</td>
              </tr>
            ) : (
              displayRows?.map((row, index) => {
                const id = getRowId(row)
                const isSelected = selection?.selected.has(id) ?? false
                const onKeyDown = onRowClick
                  ? (e: KeyboardEvent<HTMLTableRowElement>) => {
                      if (e.target !== e.currentTarget) return
                      if (e.key === 'Enter' || e.key === ' ') {
                        e.preventDefault()
                        onRowClick(row)
                      }
                    }
                  : undefined
                return (
                  // Row click is an enhancement: each row's primary cell also holds a real link/button.

                  <tr
                    key={id}
                    tabIndex={onRowClick ? 0 : undefined}
                    onClick={onRowClick ? () => onRowClick(row) : undefined}
                    onKeyDown={onKeyDown}
                    aria-selected={selection ? isSelected : undefined}
                    className={cn(
                      'border-b border-line-subtle transition-colors duration-100 last:border-0',
                      onRowClick &&
                        'cursor-pointer hover:bg-surface-2/60 focus-visible:bg-surface-2/60 focus-visible:outline-offset-[-2px]',
                      isSelected && 'bg-accent-soft hover:bg-accent-soft',
                      rowClassName?.(row),
                    )}
                  >
                    {selection ? (
                      <td className={cn(cellPad, 'w-10')} onClick={(e) => e.stopPropagation()}>
                        <Checkbox
                          aria-label={t('common:table.selectRow')}
                          checked={isSelected}
                          onCheckedChange={() => toggleOne(id)}
                        />
                      </td>
                    ) : null}
                    {columns.map((c) => (
                      <td
                        key={c.id}
                        className={cn(
                          cellPad,
                          'align-middle text-fg',
                          alignClasses[c.align ?? 'left'],
                          c.align === 'right' && 'numeric',
                          c.hideBelow && hideClasses[c.hideBelow],
                          c.className,
                        )}
                      >
                        {c.cell(row, index)}
                      </td>
                    ))}
                  </tr>
                )
              })
            )}
          </tbody>
        </table>
      </div>
      {pagination && !error && (displayRows?.length ?? 0) > 0 ? (
        <div className="border-t border-line-subtle px-3 py-2">
          <Pagination {...pagination} />
        </div>
      ) : null}
    </div>
  )
}

function DefaultEmpty() {
  const { t } = useTranslation()
  return <p className="px-4 py-10 text-center text-sm text-fg-subtle">{t('common:empty.noData')}</p>
}
