import type { PositionMap, XY } from './types'

/** easeOutCubic-like curve matching the app's --ease-out (fast start, soft landing). */
export function easeOut(t: number): number {
  const clamped = Math.min(1, Math.max(0, t))
  return 1 - Math.pow(1 - clamped, 3)
}

/**
 * Positions at progress `t` (0..1) between two layouts. Nodes only in `to`
 * start at their target (they fade in instead of flying across the map).
 */
export function interpolatePositions(
  from: PositionMap,
  to: PositionMap,
  t: number,
): Map<string, XY> {
  const k = easeOut(t)
  const out = new Map<string, XY>()
  for (const [id, end] of to) {
    const start = from.get(id)
    if (!start || k >= 1) {
      out.set(id, end)
      continue
    }
    out.set(id, { x: start.x + (end.x - start.x) * k, y: start.y + (end.y - start.y) * k })
  }
  return out
}

/**
 * Runs `onFrame(t)` on animation frames for `durationMs`, then `onDone`.
 * Returns a cancel function (cancelling skips `onDone`).
 */
export function runAnimation(
  durationMs: number,
  onFrame: (t: number) => void,
  onDone: () => void,
): () => void {
  let frame = 0
  let cancelled = false
  const start = performance.now()
  const tick = (now: number) => {
    if (cancelled) return
    const t = Math.min(1, (now - start) / durationMs)
    if (t >= 1) {
      onDone()
      return
    }
    onFrame(t)
    frame = requestAnimationFrame(tick)
  }
  frame = requestAnimationFrame(tick)
  return () => {
    cancelled = true
    cancelAnimationFrame(frame)
  }
}
