import { NODE_SIZE, STACK } from './constants'
import type { GraphModel } from './model'
import type { LayoutDirection, PositionMap, XY } from './types'

/** Prefix of the ELK-only node standing for a server's list. */
export const STACK_BLOCK_PREFIX = '__stack:'

/** One entry of a server's list (depth 1 = direct child of the server). */
export interface StackItem {
  id: string
  depth: number
}

/** A server's list as one ELK node, with each item's offset inside it. */
export interface StackBlock {
  id: string
  owner: string
  items: readonly { id: string; dx: number; dy: number }[]
  width: number
  height: number
}

/**
 * Visible stacked nodes of each server, in list order: depth-first, graph
 * order (a VM is followed by its containers). Pure.
 */
export function stackLists(
  model: GraphModel,
  visible: ReadonlySet<string>,
): Map<string, StackItem[]> {
  const lists = new Map<string, StackItem[]>()
  const collect = (parent: string, owner: string, depth: number, out: StackItem[]) => {
    for (const child of model.childrenOf.get(parent) ?? []) {
      if (!visible.has(child) || model.stackOwner.get(child) !== owner) continue
      out.push({ id: child, depth })
      collect(child, owner, depth + 1, out)
    }
  }
  for (const node of model.nodes) {
    if (node.type !== 'server' || !visible.has(node.id)) continue
    const items: StackItem[] = []
    collect(node.id, node.id, 1, items)
    if (items.length > 0) lists.set(node.id, items)
  }
  return lists
}

/** Horizontal offset of a list item from its block's left edge. */
function itemIndent(depth: number, direction: LayoutDirection): number {
  // Top-down, the connector runs down the server's left side: items sit right of it.
  const base = direction === 'DOWN' ? STACK.indent : 0
  return base + (depth - 1) * STACK.nestedIndent
}

/**
 * ELK blocks for the visible lists. Top-down, a block is at least as wide
 * as its server so ELK centres it exactly under the server, which lines
 * the items up with the server's connector. Pure.
 */
export function buildStackBlocks(
  model: GraphModel,
  visible: ReadonlySet<string>,
  direction: LayoutDirection,
): StackBlock[] {
  const blocks: StackBlock[] = []
  for (const [owner, list] of stackLists(model, visible)) {
    let y = 0
    let width = 0
    const items: { id: string; dx: number; dy: number }[] = []
    for (const item of list) {
      const type = model.byId.get(item.id)?.type
      if (!type) continue
      const size = NODE_SIZE[type]
      const dx = itemIndent(item.depth, direction)
      items.push({ id: item.id, dx, dy: y })
      y += size.height + STACK.gap
      width = Math.max(width, dx + size.width)
    }
    blocks.push({
      id: `${STACK_BLOCK_PREFIX}${owner}`,
      owner,
      items,
      width: direction === 'DOWN' ? Math.max(width, NODE_SIZE.server.width) : width,
      height: Math.max(0, y - STACK.gap),
    })
  }
  return blocks
}

/** Axis-aligned box of a laid-out node. */
export interface Rect {
  x: number
  y: number
  width: number
  height: number
}

/** Free space required around a list pulled back under its server. */
const ALIGN_MARGIN = 12

function intersects(a: Rect, b: Rect, margin: number): boolean {
  return (
    a.x < b.x + b.width + margin &&
    b.x < a.x + a.width + margin &&
    a.y < b.y + b.height + margin &&
    b.y < a.y + a.height + margin
  )
}

/**
 * Top-down, ELK may shift a list sideways to make room for a neighbour in
 * the same row (a backup target). Each list moves back exactly under its
 * server when that space is free, so its items line up with the server's
 * connector; otherwise ELK's overlap-free placement stays. Pure.
 */
export function alignStackBlocks(
  rects: ReadonlyMap<string, Rect>,
  blocks: readonly StackBlock[],
  direction: LayoutDirection,
): Map<string, Rect> {
  const out = new Map(rects)
  if (direction !== 'DOWN') return out
  for (const block of blocks) {
    const rect = out.get(block.id)
    const owner = out.get(block.owner)
    if (!rect || !owner || rect.x === owner.x) continue
    const moved = { ...rect, x: owner.x }
    let free = true
    for (const [id, other] of out) {
      if (id !== block.id && intersects(moved, other, ALIGN_MARGIN)) {
        free = false
        break
      }
    }
    if (free) out.set(block.id, moved)
  }
  return out
}

/** Replaces laid-out blocks by the positions of their items. Pure. */
export function expandStackBlocks(
  positions: PositionMap,
  blocks: readonly StackBlock[],
  direction: LayoutDirection,
): Map<string, XY> {
  const out = new Map(positions)
  for (const block of blocks) {
    const at = out.get(block.id)
    out.delete(block.id)
    if (!at) continue
    const x0 = direction === 'DOWN' ? at.x : at.x - STACK.lift
    const y0 = direction === 'DOWN' ? at.y - STACK.lift : at.y
    for (const item of block.items) out.set(item.id, { x: x0 + item.dx, y: y0 + item.dy })
  }
  return out
}

/**
 * Fits newly placed items (a VM that just appeared, the containers of a VM
 * expanded for the first time) into their server's list: each goes right
 * below its list predecessor, indented by its depth, and the rest of that
 * list moves down to make room, instead of landing on top of an existing
 * item. A new first item takes the slot of the first existing one. Lists
 * made only of new items keep the ELK placement. Pure.
 */
export function insertIntoStacks(
  model: GraphModel,
  visible: ReadonlySet<string>,
  positions: PositionMap,
  fresh: ReadonlySet<string>,
): Map<string, XY> {
  const out = new Map(positions)
  const heightOf = (id: string) => NODE_SIZE[model.byId.get(id)?.type ?? 'container'].height
  for (const list of stackLists(model, visible).values()) {
    const placed = list.filter((item) => out.has(item.id))
    const reference = placed.find((item) => !fresh.has(item.id))
    if (!reference || !placed.some((item) => fresh.has(item.id))) continue
    const refAt = out.get(reference.id) as XY
    let shift = 0
    let previous: { x: number; y: number; depth: number; height: number } | null = null
    for (const item of placed) {
      const at = out.get(item.id) as XY
      const height = heightOf(item.id)
      let next: XY
      if (!fresh.has(item.id)) {
        next = shift === 0 ? at : { x: at.x, y: at.y + shift }
      } else {
        const anchor = previous ?? { ...refAt, depth: reference.depth, height: -STACK.gap }
        next = {
          x: anchor.x + (item.depth - anchor.depth) * STACK.nestedIndent,
          y: anchor.y + anchor.height + STACK.gap,
        }
        shift += height + STACK.gap
      }
      if (next !== at) out.set(item.id, next)
      previous = { ...next, depth: item.depth, height }
    }
  }
  return out
}
