import { useTranslation } from 'react-i18next'

import type { SubnetSlot } from '@/api/types'
import { StatusBadge } from '@/components/data/StatusBadge'
import { AssetIcon } from '@/components/data/AssetIcon'
import { cn } from '@/lib/cn'

export interface GridHoverCardProps {
  slot: SubnetSlot
  /** Hovered cell; the card is positioned from its offsets. */
  cell: HTMLElement
  columns: number
  index: number
}

/**
 * One shared floating card for the hovered cell (instead of a tooltip per
 * cell). Mouse only and non-essential: the same details are in the side
 * panel for keyboard and touch users.
 */
export function GridHoverCard({ slot, cell, columns, index }: GridHoverCardProps) {
  const { t } = useTranslation('ipam')
  const column = index % columns
  // Keep the card inside the grid near the left and right edges.
  const align = column < 3 ? 'start' : column > columns - 4 ? 'end' : 'center'
  const left =
    align === 'start'
      ? cell.offsetLeft
      : align === 'end'
        ? cell.offsetLeft + cell.offsetWidth
        : cell.offsetLeft + cell.offsetWidth / 2
  const ip = slot.ip

  return (
    <div
      aria-hidden
      className={cn(
        'pointer-events-none absolute z-popover w-max max-w-64 -translate-y-full animate-fade-in rounded-md border border-line bg-surface-3 px-2.5 py-2 text-xs shadow-md motion-reduce:animate-none',
        align === 'start' && 'translate-x-0',
        align === 'center' && '-translate-x-1/2',
        align === 'end' && '-translate-x-full',
      )}
      style={{ left, top: cell.offsetTop - 6 }}
    >
      <div className="flex items-center justify-between gap-3">
        <span className="font-mono text-[0.8rem] font-medium text-fg">{slot.address}</span>
        <StatusBadge status={slot.status} kind="ip" />
      </div>
      {ip?.asset ? (
        <div className="mt-1.5 flex items-center gap-1.5 text-fg-muted">
          <AssetIcon kind={ip.asset.kind} size="sm" className="text-fg-subtle" />
          <span className="truncate">{ip.asset.name}</span>
          {ip.interface_name ? (
            <span className="font-mono text-2xs text-fg-subtle">{ip.interface_name}</span>
          ) : null}
        </div>
      ) : null}
      {ip?.dns_name ? (
        <div className="mt-1 truncate font-mono text-2xs text-fg-subtle">{ip.dns_name}</div>
      ) : null}
      {ip?.description ? (
        <div className="mt-1 line-clamp-2 text-fg-subtle">{ip.description}</div>
      ) : null}
      {slot.status === 'free' ? (
        <div className="mt-1 text-fg-subtle">{t('grid.hoverFree')}</div>
      ) : null}
    </div>
  )
}
