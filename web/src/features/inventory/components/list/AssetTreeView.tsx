import { ChevronsDownUp, ChevronsUpDown, FilterX, ListTree } from 'lucide-react'
import { useCallback, useMemo, useRef, useState, type KeyboardEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { useNavigate } from 'react-router'

import type { AssetStatus } from '@/api/types'
import { Button } from '@/components/ui/Button'
import { EmptyState } from '@/components/ui/EmptyState'
import { ErrorState } from '@/components/ui/ErrorState'
import { Skeleton } from '@/components/ui/Skeleton'

import { useAssetTree } from '../../api'
import {
  expandableKeys,
  filterGroups,
  flattenTree,
  isEmptyFilter,
  parentRowIndex,
  treeGroups,
} from '../../lib/tree'

import { TreeRowItem } from './TreeRowItem'

export interface AssetTreeViewProps {
  q: string
  status: AssetStatus | null
  locationId: string | null
  onClearFilters: () => void
}

/**
 * Location → server → VM → container hierarchy (GET /assets/tree), filtered
 * locally by name and status. Implements the WAI-ARIA tree pattern: arrows
 * move and expand, Enter opens the asset.
 */
export function AssetTreeView({ q, status, locationId, onClearFilters }: AssetTreeViewProps) {
  const { t } = useTranslation('inventory')
  const navigate = useNavigate()
  const tree = useAssetTree(locationId ? { location_id: locationId } : {})
  // null = untouched: every location group starts open, hosts start closed.
  const [expanded, setExpanded] = useState<ReadonlySet<string> | null>(null)
  const [focusKey, setFocusKey] = useState<string | null>(null)
  const rowRefs = useRef(new Map<string, HTMLLIElement>())

  const filter = useMemo(() => ({ q, status }), [q, status])
  const groups = useMemo(() => (tree.data ? treeGroups(tree.data) : []), [tree.data])
  const visible = useMemo(() => filterGroups(groups, filter), [groups, filter])
  const effective = useMemo(() => expanded ?? new Set(groups.map((g) => g.key)), [expanded, groups])
  const filtering = !isEmptyFilter(filter)
  const rows = useMemo(
    () => flattenTree(visible, effective, filtering),
    [visible, effective, filtering],
  )
  const focusIndex = Math.max(
    0,
    rows.findIndex((r) => r.key === focusKey),
  )

  const toggle = useCallback(
    (key: string) => {
      setExpanded((prev) => {
        const next = new Set(prev ?? groups.map((g) => g.key))
        if (next.has(key)) next.delete(key)
        else next.add(key)
        return next
      })
    },
    [groups],
  )

  const focusRow = (index: number) => {
    const row = rows[index]
    if (!row) return
    setFocusKey(row.key)
    rowRefs.current.get(row.key)?.focus()
  }

  const onKeyDown = (index: number) => (e: KeyboardEvent<HTMLLIElement>) => {
    const row = rows[index]
    if (!row) return
    const handled = () => {
      e.preventDefault()
      e.stopPropagation()
    }
    switch (e.key) {
      case 'ArrowDown':
        handled()
        focusRow(Math.min(rows.length - 1, index + 1))
        break
      case 'ArrowUp':
        handled()
        focusRow(Math.max(0, index - 1))
        break
      case 'Home':
        handled()
        focusRow(0)
        break
      case 'End':
        handled()
        focusRow(rows.length - 1)
        break
      case 'ArrowRight':
        handled()
        if (row.expandable && !row.expanded) toggle(row.key)
        else if (row.expanded) focusRow(index + 1)
        break
      case 'ArrowLeft':
        handled()
        if (row.expandable && row.expanded && !filtering) toggle(row.key)
        else focusRow(parentRowIndex(rows, index))
        break
      case 'Enter':
      case ' ':
        handled()
        if (row.type === 'asset' && e.key === 'Enter') void navigate(`/assets/${row.node.id}`)
        else if (row.expandable) toggle(row.key)
        break
    }
  }

  if (tree.error) {
    return (
      <div className="panel">
        <ErrorState error={tree.error} onRetry={() => void tree.refetch()} size="compact" />
      </div>
    )
  }
  if (tree.isPending) {
    return (
      <div className="flex flex-col panel" aria-busy>
        {Array.from({ length: 8 }, (_, i) => (
          <div key={i} className="flex h-10 items-center gap-2 border-b border-line-subtle px-3">
            <Skeleton className="size-4" style={{ marginLeft: `${(i % 3) * 1.5}rem` }} />
            <Skeleton className="h-3" style={{ width: `${30 + ((i * 17) % 30)}%` }} />
          </div>
        ))}
      </div>
    )
  }
  if (rows.length === 0) {
    return (
      <div className="panel">
        {filtering ? (
          <EmptyState
            size="compact"
            icon={<FilterX />}
            title={t('tree.emptyFiltered')}
            action={
              <Button size="sm" onClick={onClearFilters}>
                {t('common:filters.clearAll')}
              </Button>
            }
          />
        ) : (
          <EmptyState size="compact" icon={<ListTree />} title={t('tree.empty')} />
        )}
      </div>
    )
  }

  return (
    <div className="flex flex-col overflow-hidden panel">
      <div className="flex items-center justify-between gap-2 border-b border-line bg-surface-2/70 px-3 py-1.5">
        <span className="text-xs text-fg-subtle">{t('tree.hint')}</span>
        <div className="flex items-center gap-1">
          <Button
            size="xs"
            variant="ghost"
            icon={<ChevronsUpDown />}
            onClick={() => setExpanded(new Set(expandableKeys(groups)))}
            disabled={filtering}
          >
            {t('tree.expandAll')}
          </Button>
          <Button
            size="xs"
            variant="ghost"
            icon={<ChevronsDownUp />}
            onClick={() => setExpanded(new Set())}
            disabled={filtering}
          >
            {t('tree.collapseAll')}
          </Button>
        </div>
      </div>
      <ul role="tree" aria-label={t('tree.label')} aria-busy={tree.isFetching || undefined}>
        {rows.map((row, index) => (
          <TreeRowItem
            key={row.key}
            row={row}
            focused={index === focusIndex}
            onToggle={toggle}
            onFocusRow={() => setFocusKey(row.key)}
            onKeyDown={onKeyDown(index)}
            rowRef={(el) => {
              if (el) rowRefs.current.set(row.key, el)
              else rowRefs.current.delete(row.key)
            }}
          />
        ))}
      </ul>
    </div>
  )
}
