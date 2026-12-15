import {
  useId,
  useMemo,
  useState,
  type KeyboardEvent,
  type PointerEvent,
  type MouseEvent,
} from 'react'
import { useTranslation } from 'react-i18next'

import type { SubnetSlot } from '@/api/types'
import { cn } from '@/lib/cn'

import { lastOctet } from '../../lib/cidr'
import { GRID_KEYS, moveIndex, type GridKey } from '../../lib/gridPaging'
import { SLOT_CELL_CLASSES } from '../../lib/slotStyles'
import { GridHoverCard } from './GridHoverCard'

export interface IpGridProps {
  slots: readonly SubnetSlot[]
  columns: number
  /** Accessible name ("Addresses 10.0.0.0 to 10.0.0.255"). */
  label: string
  activeIndex: number
  onActiveChange: (index: number) => void
  /** Click or Enter on a cell. */
  onActivate: (slot: SubnetSlot, index: number) => void
  /** Previous data shown while the next page loads. */
  stale?: boolean
}

/**
 * Dense map of one /24 (or a smaller subnet): one square per address,
 * coloured and patterned by state. Cells are plain divs (no per-cell
 * components or listeners): events are delegated to the grid, the keyboard
 * moves an `aria-activedescendant` cursor, and the cell list is memoised so
 * hovering only re-renders the floating card.
 */
export function IpGrid({
  slots,
  columns,
  label,
  activeIndex,
  onActiveChange,
  onActivate,
  stale,
}: IpGridProps) {
  const { t } = useTranslation('ipam')
  const gridId = useId()
  const [hover, setHover] = useState<{ index: number; cell: HTMLElement } | null>(null)
  // A new page replaces the cell elements: drop the hover anchored to the old ones.
  const [shownSlots, setShownSlots] = useState(slots)
  if (shownSlots !== slots) {
    setShownSlots(slots)
    setHover(null)
  }
  const cellId = (i: number) => `${gridId}-c${i}`
  const active = Math.min(Math.max(0, activeIndex), Math.max(0, slots.length - 1))

  const rows = useMemo(() => {
    const out: SubnetSlot[][] = []
    for (let i = 0; i < slots.length; i += columns) out.push(slots.slice(i, i + columns))
    return out
  }, [slots, columns])

  const cells = useMemo(
    () =>
      rows.map((row, r) => (
        // display:contents keeps the ARIA row structure without breaking the CSS grid.
        <div role="row" key={r} className="contents">
          {row.map((slot, c) => {
            const index = r * columns + c
            const asset = slot.ip?.asset?.name
            return (
              <div
                key={slot.address}
                id={`${gridId}-c${index}`}
                role="gridcell"
                data-index={index}
                data-active={index === active || undefined}
                aria-selected={index === active}
                aria-label={[slot.address, t(`common:status.ip.${slot.status}`), asset]
                  .filter(Boolean)
                  .join(', ')}
                className={cn(
                  'relative grid aspect-square cursor-pointer place-items-center rounded-[4px] border font-mono leading-none select-none',
                  'transition-[transform,box-shadow] duration-100 hover:z-raised hover:scale-110 hover:shadow-md motion-reduce:transition-none motion-reduce:hover:scale-100',
                  'data-active:ring-2 data-active:ring-fg/70 data-active:ring-offset-1 data-active:ring-offset-surface-1',
                  SLOT_CELL_CLASSES[slot.status],
                )}
              >
                <span aria-hidden className="hidden text-[0.56rem] sm:block md:text-[0.6rem]">
                  {lastOctet(slot.address)}
                </span>
              </div>
            )
          })}
        </div>
      )),
    [rows, columns, active, gridId, t],
  )

  const cellFromEvent = (
    e: MouseEvent | PointerEvent,
  ): { index: number; cell: HTMLElement } | null => {
    const cell = (e.target as HTMLElement).closest<HTMLElement>('[data-index]')
    if (!cell) return null
    const index = Number(cell.dataset.index)
    return Number.isInteger(index) ? { index, cell } : null
  }

  const onKeyDown = (e: KeyboardEvent<HTMLDivElement>) => {
    if (GRID_KEYS.has(e.key)) {
      e.preventDefault()
      const next = moveIndex(active, e.key as GridKey, {
        count: slots.length,
        columns,
        ctrl: e.ctrlKey || e.metaKey,
      })
      onActiveChange(next)
      document.getElementById(cellId(next))?.scrollIntoView({ block: 'nearest' })
    } else if (e.key === 'Enter' || e.key === ' ') {
      e.preventDefault()
      const slot = slots[active]
      if (slot) onActivate(slot, active)
    }
  }

  const hoveredSlot = hover ? (slots[hover.index] ?? null) : null

  return (
    <div className="relative">
      <div
        role="grid"
        tabIndex={0}
        aria-label={label}
        aria-rowcount={rows.length}
        aria-colcount={columns}
        aria-activedescendant={slots.length > 0 ? cellId(active) : undefined}
        aria-busy={stale || undefined}
        onKeyDown={onKeyDown}
        onClick={(e) => {
          const hit = cellFromEvent(e)
          const slot = hit ? slots[hit.index] : undefined
          if (!hit || !slot) return
          onActiveChange(hit.index)
          onActivate(slot, hit.index)
        }}
        onPointerMove={(e) => {
          if (e.pointerType !== 'mouse') return
          const hit = cellFromEvent(e)
          if (hit?.index !== hover?.index) setHover(hit)
        }}
        onPointerLeave={() => setHover(null)}
        style={{ gridTemplateColumns: `repeat(${columns}, minmax(0, 1fr))` }}
        className={cn(
          'group grid gap-[3px] rounded-md p-1 outline-offset-4 transition-opacity duration-200 sm:gap-1',
          stale && 'opacity-60',
        )}
      >
        {cells}
      </div>
      {hover && hoveredSlot ? (
        <GridHoverCard slot={hoveredSlot} cell={hover.cell} columns={columns} index={hover.index} />
      ) : null}
    </div>
  )
}
