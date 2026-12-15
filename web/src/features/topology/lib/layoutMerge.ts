import type { PositionMap, XY } from './types'

/** Inputs of mergePositions. */
export interface MergeInput {
  /** Node ids that need a position (usually the visible nodes). */
  ids: readonly string[]
  /** Containment parent of each node. */
  parentOf: ReadonlyMap<string, string | null>
  /** Positions the user arranged (saved layout, drags). They always win. */
  known: PositionMap
  /** Fresh ELK positions of the same graph. */
  computed: PositionMap
}

/**
 * Combines known positions with an ELK result. Known nodes never move. A new
 * node is anchored to its nearest positioned ancestor, keeping the offset
 * ELK chose between them, so a new VM appears under its server even when the
 * server was dragged far away. Nodes without such an ancestor use the ELK
 * frame shifted onto the known layout (median offset of the nodes both
 * have), so they land in a consistent place instead of on top of others.
 * Pure: returns a new map with an entry for every id that could be placed.
 */
export function mergePositions({ ids, parentOf, known, computed }: MergeInput): Map<string, XY> {
  const out = new Map<string, XY>()
  const shift = frameShift(known, computed)

  for (const id of ids) {
    const fixed = known.get(id)
    if (fixed) {
      out.set(id, fixed)
      continue
    }
    const own = computed.get(id)
    if (!own) continue
    const anchor = nearestAnchor(id, parentOf, known, computed)
    if (anchor) {
      out.set(id, {
        x: anchor.known.x + (own.x - anchor.computed.x),
        y: anchor.known.y + (own.y - anchor.computed.y),
      })
    } else {
      out.set(id, { x: own.x + shift.x, y: own.y + shift.y })
    }
  }
  return out
}

function nearestAnchor(
  id: string,
  parentOf: ReadonlyMap<string, string | null>,
  known: PositionMap,
  computed: PositionMap,
): { known: XY; computed: XY } | null {
  const seen = new Set<string>([id])
  let current = parentOf.get(id) ?? null
  while (current && !seen.has(current)) {
    seen.add(current)
    const k = known.get(current)
    const c = computed.get(current)
    if (k && c) return { known: k, computed: c }
    current = parentOf.get(current) ?? null
  }
  return null
}

/** Median translation from the ELK frame to the known frame ({0,0} when unrelated). */
export function frameShift(known: PositionMap, computed: PositionMap): XY {
  const dx: number[] = []
  const dy: number[] = []
  for (const [id, k] of known) {
    const c = computed.get(id)
    if (!c) continue
    dx.push(k.x - c.x)
    dy.push(k.y - c.y)
  }
  return { x: median(dx), y: median(dy) }
}

function median(values: number[]): number {
  if (values.length === 0) return 0
  const sorted = [...values].sort((a, b) => a - b)
  const mid = Math.floor(sorted.length / 2)
  return sorted.length % 2 === 1
    ? (sorted[mid] as number)
    : ((sorted[mid - 1] as number) + (sorted[mid] as number)) / 2
}

/** Rounds to whole pixels and optionally snaps to a grid. */
export function snapPosition(position: XY, grid: number | null): XY {
  if (!grid) return { x: Math.round(position.x), y: Math.round(position.y) }
  return { x: Math.round(position.x / grid) * grid, y: Math.round(position.y / grid) * grid }
}

/** Positions of a saved layout as a map (invalid entries are skipped). */
export function positionsFromRecord(
  record: Record<string, { x: number; y: number }>,
): Map<string, XY> {
  const out = new Map<string, XY>()
  for (const [id, value] of Object.entries(record)) {
    if (value && Number.isFinite(value.x) && Number.isFinite(value.y)) {
      out.set(id, { x: value.x, y: value.y })
    }
  }
  return out
}

/**
 * Positions to save: rounded, visible nodes first so they are never the
 * ones dropped when the 10 000-entry limit is reached.
 */
export function positionsToRecord(
  positions: PositionMap,
  priority: readonly string[],
  limit: number,
): Record<string, XY> {
  const out: Record<string, XY> = {}
  let count = 0
  const add = (id: string, value: XY | undefined) => {
    if (!value || count >= limit || id in out) return
    out[id] = { x: Math.round(value.x), y: Math.round(value.y) }
    count++
  }
  for (const id of priority) add(id, positions.get(id))
  for (const [id, value] of positions) add(id, value)
  return out
}
