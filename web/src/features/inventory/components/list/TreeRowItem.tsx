import { ChevronRight, MapPin } from 'lucide-react'
import type { KeyboardEvent, Ref } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'

import { AssetIcon } from '@/components/data/AssetIcon'
import { StatusDot } from '@/components/data/StatusDot'
import { cn } from '@/lib/cn'
import { ASSET_STATUSES } from '@/lib/status'

import type { TreeRow } from '../../lib/tree'
import { CountryFlag } from '../shared/CountryFlag'

export interface TreeRowItemProps {
  row: TreeRow
  focused: boolean
  onToggle: (key: string) => void
  onFocusRow: () => void
  onKeyDown: (e: KeyboardEvent<HTMLLIElement>) => void
  rowRef: Ref<HTMLLIElement>
}

/** One line of the location → server → VM → container tree (a treeitem). */
export function TreeRowItem({
  row,
  focused,
  onToggle,
  onFocusRow,
  onKeyDown,
  rowRef,
}: TreeRowItemProps) {
  const { t } = useTranslation('inventory')
  const label =
    row.type === 'group' ? (row.group.location?.name ?? t('tree.unassigned')) : row.node.name
  return (
    <li
      ref={rowRef}
      role="treeitem"
      aria-level={row.depth + 1}
      aria-expanded={row.expandable ? row.expanded : undefined}
      aria-selected={focused}
      aria-label={label}
      tabIndex={focused ? 0 : -1}
      onKeyDown={onKeyDown}
      onFocus={onFocusRow}
      className={cn(
        'flex h-10 cursor-default items-center gap-2 border-b border-line-subtle pr-3 text-sm outline-none last:border-0',
        'hover:bg-surface-2/60 focus-visible:bg-surface-2/80 focus-visible:shadow-[inset_2px_0_0_var(--c-accent)]',
        row.type === 'group' && 'bg-surface-2/40 font-medium',
      )}
      style={{ paddingLeft: `${0.75 + row.depth * 1.5}rem` }}
    >
      {row.expandable ? (
        <button
          type="button"
          tabIndex={-1}
          aria-hidden
          onClick={() => onToggle(row.key)}
          className="grid size-5 shrink-0 place-items-center rounded-xs text-fg-subtle hover:bg-surface-3 hover:text-fg"
        >
          <ChevronRight
            className={cn(
              'size-3.5 transition-transform duration-150 motion-reduce:transition-none',
              row.expanded && 'rotate-90',
            )}
          />
        </button>
      ) : (
        <span aria-hidden className="size-5 shrink-0" />
      )}
      {row.type === 'group' ? (
        <>
          <MapPin className="size-4 shrink-0 text-fg-subtle" aria-hidden />
          <span className="truncate text-fg">{label}</span>
          {row.group.location ? (
            <span className="hidden items-center gap-1.5 truncate text-xs font-normal text-fg-subtle sm:inline-flex">
              <CountryFlag code={row.group.location.country_code} />
              {[row.group.location.city, row.group.location.provider].filter(Boolean).join(' · ')}
            </span>
          ) : null}
          <span className="ml-auto flex shrink-0 items-center gap-3 text-xs font-normal text-fg-subtle">
            {ASSET_STATUSES.filter((s) => row.counts[s] > 0 && s !== 'up').map((s) => (
              <span key={s} className="hidden items-center gap-1 numeric sm:inline-flex">
                <StatusDot status={s} size="sm" pulse={false} />
                {row.counts[s]}
                <span className="sr-only">{t(`common:status.asset.${s}`)}</span>
              </span>
            ))}
            <span className="numeric">{t('tree.assetCount', { count: row.total })}</span>
          </span>
        </>
      ) : (
        <>
          <StatusDot status={row.node.status} size="md" />
          <AssetIcon
            kind={row.node.kind}
            subtype={row.node.subtype}
            size="sm"
            className="shrink-0 text-fg-subtle"
          />
          {/* Mouse users get a real link; keyboard users press Enter on the treeitem. */}
          <Link
            to={`/assets/${row.node.id}`}
            tabIndex={-1}
            className="truncate text-fg underline-offset-2 hover:text-accent-ink hover:underline"
          >
            {row.node.name}
          </Link>
          <span className="ml-auto flex shrink-0 items-center gap-2 text-xs text-fg-subtle">
            <span className="hidden sm:inline">
              {row.node.subtype
                ? t(`subtypes.${row.node.subtype}`, { defaultValue: row.node.subtype })
                : t(`common:assetKind.${row.node.kind}`)}
            </span>
            <span className="w-20 text-right">{t(`common:status.asset.${row.node.status}`)}</span>
          </span>
        </>
      )}
    </li>
  )
}
