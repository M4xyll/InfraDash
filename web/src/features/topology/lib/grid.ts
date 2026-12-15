import type { TopoEdge } from '@/api/types'

import type { VisibleSubset } from './collapse'
import { GRID, LAYER_GAP, NODE_SIZE, STACK } from './constants'
import type { GraphModel } from './model'
import type { StackBlock } from './stacking'
import type { LayoutDirection, PositionMap, XY } from './types'

/** Prefix of the ELK-only node standing for a wrapped server row. */
export const GRID_BLOCK_PREFIX = '__grid:'

/** Row key of the servers without a visible location (they share one row). */
const NO_LOCATION = '__none'

/** Where a server of a wrapped row sits: `lane` 0 is the row nearest its location. */
export interface GridSlot {
  row: string
  lane: number
  slot: number
}

/** A wrapped row as one ELK node: its servers and their lists, pre-placed. */
export interface GridBlock {
  id: string
  /** Servers of the row, in graph order. */
  servers: readonly string[]
  items: readonly { id: string; dx: number; dy: number }[]
  width: number
  height: number
}

/**
 * Visible servers grouped by the row they share in the tree: their
 * location's, or the location-less one. Graph order. Pure.
 */
export function serverRows(model: GraphModel, visible: ReadonlySet<string>): Map<string, string[]> {
  const rows = new Map<string, string[]>()
  for (const node of model.nodes) {
    if (node.type !== 'server' || !visible.has(node.id)) continue
    const parent = model.parentOf.get(node.id)
    const key = parent && visible.has(parent) ? parent : NO_LOCATION
    const row = rows.get(key)
    if (row) row.push(node.id)
    else rows.set(key, [node.id])
  }
  return rows
}

/**
 * Servers per wrapped row (top-down) or column (left to right); `count`
 * when the row stays whole. Server cells are narrow and tall top-down (the
 * list hangs below), wide and short left to right: the ratios keep a big
 * location roughly square, and lanes are balanced (no lonely last server).
 */
export function laneLength(count: number, direction: LayoutDirection): number {
  if (count <= GRID.threshold) return count
  const target = Math.max(2, Math.ceil(Math.sqrt(count * (direction === 'DOWN' ? 2 : 0.5))))
  return Math.ceil(count / Math.ceil(count / target))
}

/** Slot of every server that belongs to a wrapped row. Pure. */
export function gridSlots(
  model: GraphModel,
  visible: ReadonlySet<string>,
  direction: LayoutDirection,
): Map<string, GridSlot> {
  const slots = new Map<string, GridSlot>()
  for (const [row, servers] of serverRows(model, visible)) {
    const length = laneLength(servers.length, direction)
    if (length >= servers.length) continue
    servers.forEach((id, i) => {
      slots.set(id, { row, lane: Math.floor(i / length), slot: i % length })
    })
  }
  return slots
}

/** Slots per visible subset: edges are rebuilt far more often than the subset changes. */
const slotCache = new WeakMap<
  VisibleSubset,
  { direction: LayoutDirection; slots: Map<string, GridSlot> }
>()

/** Memoised gridSlots for a visible subset (subsets are immutable). */
export function gridSlotsOf(
  model: GraphModel,
  subset: VisibleSubset,
  direction: LayoutDirection,
): ReadonlyMap<string, GridSlot> {
  const cached = slotCache.get(subset)
  if (cached?.direction === direction) return cached.slots
  const slots = gridSlots(model, subset.ids, direction)
  slotCache.set(subset, { direction, slots })
  return slots
}

/**
 * Edges into a server beyond the first lane of a wrapped row run down the
 * gutter before its column instead of across the lanes in between: the
 * offset of that gutter from the server's centre. Null for other edges.
 */
export function gutterOffset(
  edge: TopoEdge,
  slots: ReadonlyMap<string, GridSlot>,
  direction: LayoutDirection,
): number | null {
  if (edge.type !== 'contains' && edge.type !== 'uplink') return null
  const slot = slots.get(edge.target)
  if (!slot || slot.lane === 0) return null
  const size = NODE_SIZE.server
  return -((direction === 'DOWN' ? size.width : size.height) / 2 + GRID.slotGap / 2)
}

interface Cell {
  width: number
  height: number
  items: { id: string; dx: number; dy: number }[]
}

/** A server with its list where ELK would put it (see expandStackBlocks). */
function cellOf(id: string, stack: StackBlock | undefined, direction: LayoutDirection): Cell {
  const server = NODE_SIZE.server
  const items = [{ id, dx: 0, dy: 0 }]
  if (!stack) return { width: server.width, height: server.height, items }
  const offset = LAYER_GAP[direction] - STACK.lift
  if (direction === 'DOWN') {
    const top = server.height + offset
    for (const item of stack.items) items.push({ id: item.id, dx: item.dx, dy: top + item.dy })
    return {
      width: Math.max(server.width, stack.width),
      height: top + stack.height,
      items,
    }
  }
  const left = server.width + offset
  for (const item of stack.items) items.push({ id: item.id, dx: left + item.dx, dy: item.dy })
  return { width: left + stack.width, height: Math.max(server.height, stack.height), items }
}

/** Start of each track given the track sizes and the gap between tracks. */
function starts(sizes: readonly number[], gap: number): number[] {
  const out: number[] = []
  let at = 0
  for (const size of sizes) {
    out.push(at)
    at += size + gap
  }
  return out
}

const sum = (sizes: readonly number[], gap: number) =>
  sizes.reduce((total, size) => total + size, 0) + Math.max(0, sizes.length - 1) * gap

/**
 * One ELK block per wrapped row: servers fill a lane (a row top-down, a
 * column left to right) then the next one; slots line up across lanes so
 * the gaps between them form straight gutters for the connectors. Pure.
 */
export function buildGridBlocks(
  model: GraphModel,
  visible: ReadonlySet<string>,
  stacks: readonly StackBlock[],
  direction: LayoutDirection,
): GridBlock[] {
  const stackByOwner = new Map(stacks.map((block) => [block.owner, block]))
  const down = direction === 'DOWN'
  const grids: GridBlock[] = []
  for (const [row, servers] of serverRows(model, visible)) {
    const length = laneLength(servers.length, direction)
    if (length >= servers.length) continue
    const cells = servers.map((id) => cellOf(id, stackByOwner.get(id), direction))
    const slotSizes = new Array<number>(length).fill(0)
    const laneSizes = new Array<number>(Math.ceil(servers.length / length)).fill(0)
    cells.forEach((cell, i) => {
      const along = down ? cell.width : cell.height
      const across = down ? cell.height : cell.width
      slotSizes[i % length] = Math.max(slotSizes[i % length] ?? 0, along)
      laneSizes[Math.floor(i / length)] = Math.max(laneSizes[Math.floor(i / length)] ?? 0, across)
    })
    const slotStarts = starts(slotSizes, GRID.slotGap)
    const laneStarts = starts(laneSizes, GRID.laneGap)
    const items: { id: string; dx: number; dy: number }[] = []
    cells.forEach((cell, i) => {
      const along = slotStarts[i % length] ?? 0
      const across = laneStarts[Math.floor(i / length)] ?? 0
      const x0 = down ? along : across
      const y0 = down ? across : along
      for (const item of cell.items) items.push({ id: item.id, dx: x0 + item.dx, dy: y0 + item.dy })
    })
    const along = sum(slotSizes, GRID.slotGap)
    const across = sum(laneSizes, GRID.laneGap)
    grids.push({
      id: `${GRID_BLOCK_PREFIX}${row}`,
      servers,
      items,
      width: down ? along : across,
      height: down ? across : along,
    })
  }
  return grids
}

/** Replaces laid-out grid blocks by the positions of their items. Pure. */
export function expandGridBlocks(
  positions: PositionMap,
  grids: readonly GridBlock[],
): Map<string, XY> {
  const out = new Map(positions)
  for (const grid of grids) {
    const at = out.get(grid.id)
    out.delete(grid.id)
    if (!at) continue
    for (const item of grid.items) out.set(item.id, { x: at.x + item.dx, y: at.y + item.dy })
  }
  return out
}
