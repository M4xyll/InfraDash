/**
 * Rolling window of live total bandwidth samples (`bandwidth.total`, every
 * 5 s), seeded with recent history so the chart is never empty on arrival.
 * Pure and immutable: every change returns a new array, an ignored sample
 * returns the same array (cheap equality for React state).
 */

/** One point of the rolling chart. */
export interface RatePoint {
  ts: string
  /** Epoch ms of `ts` (cached for trimming). */
  t: number
  rx_bps: number
  tx_bps: number
}

/** Minimal sample shape (BandwidthTotal and BandwidthPoint both fit). */
export interface RateSample {
  ts: string
  rx_bps: number
  tx_bps: number
}

/** The live chart shows the last 10 minutes. */
export const LIVE_WINDOW_MS = 10 * 60_000

/** Hard cap, in case a burst of events arrives faster than expected. */
export const MAX_POINTS = 600

function toPoint(sample: RateSample): RatePoint | null {
  const t = Date.parse(sample.ts)
  if (!Number.isFinite(t) || !Number.isFinite(sample.rx_bps) || !Number.isFinite(sample.tx_bps)) {
    return null
  }
  return {
    ts: sample.ts,
    t,
    rx_bps: Math.max(0, sample.rx_bps),
    tx_bps: Math.max(0, sample.tx_bps),
  }
}

/** Drops points older than `windowMs` before `end`, then caps the length. */
function trim(points: RatePoint[], end: number, windowMs: number): RatePoint[] {
  const from = end - windowMs
  let start = 0
  while (start < points.length && (points[start]?.t ?? 0) < from) start++
  start = Math.max(start, points.length - MAX_POINTS)
  return start === 0 ? points : points.slice(start)
}

/**
 * Appends a live sample. Samples that are not newer than the last point
 * (duplicates, out-of-order events) are ignored.
 */
export function pushSample(
  buffer: readonly RatePoint[],
  sample: RateSample,
  windowMs = LIVE_WINDOW_MS,
): readonly RatePoint[] {
  const point = toPoint(sample)
  if (!point) return buffer
  const last = buffer[buffer.length - 1]
  if (last && point.t <= last.t) return buffer
  return trim([...buffer, point], point.t, windowMs)
}

/**
 * Merges history (seed) with live points already received, sorted and
 * de-duplicated by time, keeping only the window ending at `now` (or at the
 * newest point when the clock lags behind the server).
 */
export function mergeSeed(
  seed: readonly RateSample[],
  live: readonly RatePoint[],
  now: number,
  windowMs = LIVE_WINDOW_MS,
): readonly RatePoint[] {
  const byTime = new Map<number, RatePoint>()
  for (const sample of seed) {
    const p = toPoint(sample)
    if (p) byTime.set(p.t, p)
  }
  // Live values win over history for the same instant.
  for (const p of live) byTime.set(p.t, p)
  const sorted = [...byTime.values()].sort((a, b) => a.t - b.t)
  const end = Math.max(now, sorted[sorted.length - 1]?.t ?? now)
  return trim(sorted, end, windowMs)
}
