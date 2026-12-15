import { NODE_SIZE } from './constants'
import type { GraphModel } from './model'
import type { LayoutDirection, XY } from './types'

const GAP = 32
const LAYER_GAP = 96

/**
 * Plain tiered layout used only when the ELK worker is unavailable: one row
 * (or column) per containment depth, in graph order. Keeps the map usable
 * instead of stacking every node at the origin. Pure.
 */
export function fallbackPositions(
  model: GraphModel,
  ids: readonly string[],
  direction: LayoutDirection,
): Map<string, XY> {
  const present = new Set(ids)
  const depthOf = (id: string): number => {
    let depth = 0
    let current = model.parentOf.get(id) ?? null
    const seen = new Set<string>()
    while (current && present.has(current) && !seen.has(current)) {
      seen.add(current)
      depth++
      current = model.parentOf.get(current) ?? null
    }
    // The internet node sits above every location/server tier.
    return model.byId.get(id)?.type === 'internet' ? 0 : depth + 1
  }

  const tiers = new Map<number, string[]>()
  for (const id of ids) {
    const depth = depthOf(id)
    const tier = tiers.get(depth)
    if (tier) tier.push(id)
    else tiers.set(depth, [id])
  }

  const out = new Map<string, XY>()
  let offset = 0
  for (const depth of [...tiers.keys()].sort((a, b) => a - b)) {
    const tier = tiers.get(depth) ?? []
    let cursor = 0
    let thickness = 0
    for (const id of tier) {
      const type = model.byId.get(id)?.type
      if (!type) continue
      const size = NODE_SIZE[type]
      if (direction === 'DOWN') {
        out.set(id, { x: cursor, y: offset })
        cursor += size.width + GAP
        thickness = Math.max(thickness, size.height)
      } else {
        out.set(id, { x: offset, y: cursor })
        cursor += size.height + GAP / 2
        thickness = Math.max(thickness, size.width)
      }
    }
    offset += thickness + LAYER_GAP
  }
  return out
}
