import { ChevronDown } from 'lucide-react'
import { memo } from 'react'
import { useTranslation } from 'react-i18next'

import { Tooltip } from '@/components/ui/Tooltip'
import { cn } from '@/lib/cn'
import { formatNumber } from '@/lib/format'

import { useTopologyStoreApi } from '../../state/storeContext'

export interface CollapseToggleProps {
  nodeId: string
  collapsed: boolean
  /** Direct children. */
  childCount: number
  /** Descendants hidden while collapsed. */
  hiddenCount: number
  className?: string
}

/** Folds or unfolds a node's subtree. `nodrag` so it never starts a drag. */
export const CollapseToggle = memo(function CollapseToggle({
  nodeId,
  collapsed,
  childCount,
  hiddenCount,
  className,
}: CollapseToggleProps) {
  const { t } = useTranslation('topology')
  const store = useTopologyStoreApi()
  const label = collapsed
    ? t('node.expand', { count: hiddenCount })
    : t('node.collapse', { count: childCount })
  return (
    <Tooltip content={label} side="bottom">
      <button
        type="button"
        aria-label={label}
        aria-expanded={!collapsed}
        onClick={(event) => {
          event.stopPropagation()
          store.toggleCollapse(nodeId)
        }}
        onDoubleClick={(event) => event.stopPropagation()}
        className={cn(
          'nodrag nopan inline-flex h-6 shrink-0 items-center gap-0.5 rounded-md border px-1.5 text-2xs font-medium transition-colors',
          collapsed
            ? 'border-accent-line bg-accent-soft text-accent-ink hover:bg-accent-soft/80'
            : 'border-line bg-surface-2 text-fg-muted hover:border-line-strong hover:text-fg',
          className,
        )}
      >
        <ChevronDown
          aria-hidden
          className={cn('size-3 transition-transform duration-200', collapsed && '-rotate-90')}
        />
        <span className="numeric">
          {collapsed ? `+${formatNumber(hiddenCount)}` : formatNumber(childCount)}
        </span>
      </button>
    </Tooltip>
  )
})
