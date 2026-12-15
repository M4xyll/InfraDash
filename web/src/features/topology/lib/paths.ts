import { GRID, LAYER_GAP } from './constants'
import type { LayoutDirection } from './types'

/** Corner radius of list connectors. */
const RADIUS = 8
/** Drop below the host before a connector jogs sideways to its list. */
const JOG = 16

/** Vertical segment down (or up) to `toY`. */
function down(x: number, toY: number): string {
  return `L ${x} ${toY}`
}

/**
 * Connector from a list host's spine (its bottom-left handle at sx, sy) to
 * the left side of a list item (tx, ty). Items sit `gap` px right of their
 * list's own spine; every item of a list shares the vertical run, so the
 * list reads as a tree outline. When ELK had to shift the list sideways,
 * the connector first drops a little, jogs over to the list's spine, then
 * runs down. Returns null when the item is not below the host (moved by
 * hand): callers fall back to a step path.
 */
export function elbowPath(
  sx: number,
  sy: number,
  tx: number,
  ty: number,
  gap: number,
): string | null {
  const spine = tx - gap
  const r = Math.min(RADIUS, gap)
  if (gap < 2) return null
  if (Math.abs(spine - sx) < 1) {
    if (ty - sy < r) return null
    return `M ${sx} ${sy} ${down(sx, ty - r)} Q ${sx} ${ty} ${sx + r} ${ty} L ${tx} ${ty}`
  }
  const jogY = sy + JOG
  if (ty - jogY < 2 * r) return null
  const dir = spine > sx ? 1 : -1
  const jr = Math.min(r, JOG / 2, Math.abs(spine - sx) / 2)
  return [
    `M ${sx} ${sy}`,
    down(sx, jogY - jr),
    `Q ${sx} ${jogY} ${sx + dir * jr} ${jogY}`,
    `L ${spine - dir * jr} ${jogY}`,
    `Q ${spine} ${jogY} ${spine} ${jogY + jr}`,
    down(spine, ty - r),
    `Q ${spine} ${ty} ${spine + r} ${ty}`,
    `L ${tx} ${ty}`,
  ].join(' ')
}

/** An SVG path with the point its label (if any) is centred on. */
export interface RoutedPath {
  path: string
  labelX: number
  labelY: number
}

type Point = readonly [number, number]

/** Polyline with rounded corners (radius clamped to half of each segment). */
export function roundedPolyline(points: readonly Point[], radius: number): string {
  const first = points[0]
  if (!first) return ''
  const parts = [`M ${first[0]} ${first[1]}`]
  for (let i = 1; i < points.length - 1; i++) {
    const [px, py] = points[i - 1] as Point
    const [cx, cy] = points[i] as Point
    const [nx, ny] = points[i + 1] as Point
    const inLength = Math.hypot(cx - px, cy - py)
    const outLength = Math.hypot(nx - cx, ny - cy)
    const r = Math.min(radius, inLength / 2, outLength / 2)
    if (r < 0.5) {
      parts.push(`L ${cx} ${cy}`)
      continue
    }
    const ax = cx - ((cx - px) / inLength) * r
    const ay = cy - ((cy - py) / inLength) * r
    const bx = cx + ((nx - cx) / outLength) * r
    const by = cy + ((ny - cy) / outLength) * r
    parts.push(`L ${ax} ${ay}`, `Q ${cx} ${cy} ${bx} ${by}`)
  }
  const last = points[points.length - 1] as Point
  if (points.length > 1) parts.push(`L ${last[0]} ${last[1]}`)
  return parts.join(' ')
}

/**
 * Connector into a server of a wrapped row (grid.ts), beyond its first
 * lane: it leaves the source like its siblings, runs along to the gutter
 * before the server's column (`offset` from the server's centre), down the
 * gutter, and turns into the server in the gap just before its lane, rather
 * than cutting through the lanes in between. Left to right the same route
 * is mirrored on the diagonal. Null when the server is not beyond the
 * source (moved by hand): callers fall back to a step path.
 */
export function gutterPath(
  sx: number,
  sy: number,
  tx: number,
  ty: number,
  offset: number,
  direction: LayoutDirection,
): RoutedPath | null {
  const down = direction === 'DOWN'
  // u runs along the flow (down or right), v across it.
  const [su, sv, tu, tv] = down ? [sy, sx, ty, tx] : [sx, sy, tx, ty]
  const bus = su + LAYER_GAP[direction] / 2
  const entry = tu - GRID.laneGap / 2
  if (entry - bus < 2 * RADIUS) return null
  const trunk = tv + offset
  const flow: Point[] = [
    [su, sv],
    [bus, sv],
    [bus, trunk],
    [entry, trunk],
    [entry, tv],
    [tu, tv],
  ]
  const toXY = ([u, v]: Point): Point => (down ? [v, u] : [u, v])
  const [labelX, labelY] = toXY([(bus + entry) / 2, trunk])
  return { path: roundedPolyline(flow.map(toXY), RADIUS), labelX, labelY }
}
