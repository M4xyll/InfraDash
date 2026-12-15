import type { NodeChangeset } from '@xyflow/react'

import { descendantsOf, type GraphModel } from './model'
import type { PositionMap, TopoFlowNode, XY } from './types'

/**
 * Final positions carried by a React Flow changeset: the last frame of a
 * mouse drag, a keyboard (arrow key) move, or a cancelled drag putting
 * nodes back. All of them arrive as `position` changes with
 * `dragging: false`; intermediate drag frames have `dragging: true`.
 */
export function settledMoves(changes: NodeChangeset<TopoFlowNode>): Map<string, XY> {
  const out = new Map<string, XY>()
  for (const change of changes.getByType('position')) {
    if (change.dragging === false && change.position) out.set(change.id, change.position)
  }
  return out
}

/**
 * Applies settled moves to the arrangement. A collapsed node carries its
 * hidden subtree along, so expanding it later unfolds the children around
 * the node's new place instead of where it used to be. Returns null when
 * nothing actually moved (a click, a cancelled drag). Pure.
 */
export function applyMoves(
  model: GraphModel | null,
  collapsed: ReadonlySet<string>,
  positions: PositionMap,
  moves: ReadonlyMap<string, XY>,
): Map<string, XY> | null {
  let next: Map<string, XY> | null = null
  for (const [id, to] of moves) {
    const from = positions.get(id)
    if (from && from.x === to.x && from.y === to.y) continue
    next ??= new Map(positions)
    next.set(id, to)
    if (!from || !model || !collapsed.has(id)) continue
    const dx = to.x - from.x
    const dy = to.y - from.y
    for (const child of descendantsOf(model, id)) {
      if (moves.has(child)) continue
      const at = next.get(child)
      if (at) next.set(child, { x: at.x + dx, y: at.y + dy })
    }
  }
  return next
}
