import type { BandwidthPoint, BandwidthTotal } from '@/api/types'

/** Options of the rolling bandwidth buffer. */
export interface BufferOptions {
  /** Points older than `newest - windowMs` are dropped. */
  windowMs: number
  /**
   * Expected spacing of the series (the history step). A sample closer than
   * this to the last settled point moves the live edge instead of adding a
   * point, so 5-second events do not crowd a 2-minute-step 24 h chart.
   */
  stepMs?: number
}

const at = (p: BandwidthPoint): number => Date.parse(p.ts)

/** A `bandwidth.total` event as a chart point. */
export function toPoint(total: Pick<BandwidthTotal, 'ts' | 'rx_bps' | 'tx_bps'>): BandwidthPoint {
  return { ts: total.ts, rx_bps: total.rx_bps, tx_bps: total.tx_bps }
}

/** Drops points older than `minTs` (points are in chronological order). */
export function trimBefore(
  points: readonly BandwidthPoint[],
  minTs: number,
): readonly BandwidthPoint[] {
  const first = points.findIndex((p) => at(p) >= minTs)
  if (first === 0) return points
  return first === -1 ? [] : points.slice(first)
}

/**
 * Appends a live sample. Stale or duplicate samples (not newer than the last
 * point) are ignored and the same array is returned, so React can bail out.
 */
export function appendSample(
  buffer: readonly BandwidthPoint[],
  sample: BandwidthPoint,
  options: BufferOptions,
): readonly BandwidthPoint[] {
  const ts = at(sample)
  if (!Number.isFinite(ts)) return buffer
  const last = buffer.at(-1)
  if (last && at(last) >= ts) return buffer
  const settled = buffer.at(-2)
  const replaceEdge =
    options.stepMs !== undefined && last && settled && ts - at(settled) < options.stepMs
  const next = replaceEdge ? [...buffer.slice(0, -1), sample] : [...buffer, sample]
  return trimBefore(next, ts - options.windowMs)
}

/**
 * History from the API followed by the live samples received since, trimmed
 * to the window. Samples already covered by the history are skipped.
 */
export function mergeSeries(
  history: readonly BandwidthPoint[],
  live: readonly BandwidthPoint[],
  options: BufferOptions,
): readonly BandwidthPoint[] {
  let merged: readonly BandwidthPoint[] = history.filter((p) => Number.isFinite(at(p)))
  for (const sample of live) merged = appendSample(merged, sample, options)
  const newest = merged.at(-1)
  return newest ? trimBefore(merged, at(newest) - options.windowMs) : merged
}

/** Total throughput (in + out) over the last `spanMs` of the series, oldest first. */
export function totalsSince(points: readonly BandwidthPoint[], spanMs: number): number[] {
  const newest = points.at(-1)
  if (!newest) return []
  return trimBefore(points, at(newest) - spanMs).map((p) => p.rx_bps + p.tx_bps)
}
