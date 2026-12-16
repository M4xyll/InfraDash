/**
 * Visual encoding of address states, shared by the grid cells, the legend,
 * the usage bars and the donut. Each state differs by more than colour:
 * fill vs outline vs hatching vs strike, so the map reads in greyscale too.
 */
import type { SlotStatus } from '@/api/types'

import type { UsageSegmentKey } from './usage'

/** Order of the legend. */
export const SLOT_STATUSES: readonly SlotStatus[] = [
  'free',
  'assigned',
  'reserved',
  'dhcp',
  'deprecated',
  'gateway',
  'network',
  'broadcast',
  'not_ours',
]

const HATCH =
  'bg-[repeating-linear-gradient(135deg,currentColor_0_1.5px,transparent_1.5px_5px)] bg-clip-padding'

/** Classes of a grid cell (and its legend swatch) per state. */
export const SLOT_CELL_CLASSES: Record<SlotStatus, string> = {
  free: 'border-line bg-surface-inset text-fg-faint',
  assigned: 'border-transparent bg-accent text-accent-fg',
  reserved: `border-degraded/70 bg-degraded-soft text-degraded ${HATCH}`,
  dhcp: 'border-transparent bg-maintenance-solid text-bg',
  deprecated: 'border-unknown/60 bg-unknown-soft text-unknown line-through',
  gateway: 'border-2 border-accent bg-accent-soft text-accent-ink',
  network: `border-line-strong bg-surface-3 text-fg-faint ${HATCH}`,
  broadcast: `border-line-strong bg-surface-3 text-fg-faint ${HATCH}`,
  not_ours: `border-line border-dashed bg-surface-inset text-fg-faint ${HATCH}`,
}

/** Solid fill of each used segment (bars and donut). */
export const SEGMENT_FILL_CLASSES: Record<UsageSegmentKey, string> = {
  assigned: 'bg-accent',
  reserved: 'bg-degraded-solid',
  dhcp: 'bg-maintenance-solid',
  deprecated: 'bg-unknown-solid',
}

/** SVG stroke of each used segment (donut). */
export const SEGMENT_STROKES: Record<UsageSegmentKey, string> = {
  assigned: 'var(--c-accent)',
  reserved: 'var(--c-degraded-solid)',
  dhcp: 'var(--c-maintenance-solid)',
  deprecated: 'var(--c-unknown-solid)',
}

/**
 * States a user can act on from the grid (the others are structural). A
 * "not ours" slot is actionable through the explicit override flow.
 */
export function isActionableSlot(status: SlotStatus): boolean {
  return status !== 'network' && status !== 'broadcast'
}
