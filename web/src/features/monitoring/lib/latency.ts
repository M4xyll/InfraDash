import type { MonitorResult } from '@/api/types'

/** One point of the latency chart. */
export interface LatencyDatum {
  ts: string
  /** Response time of a passing check; null for failures and gaps. */
  latency: number | null
}

/**
 * Chart data: failed checks become gaps (their latency is a timeout, not a
 * response time) so the line never dives or spikes on an outage.
 */
export function toLatencySeries(points: readonly MonitorResult[]): LatencyDatum[] {
  return points.map((p) => ({
    ts: p.ts,
    latency: p.ok && p.latency_ms !== null && Number.isFinite(p.latency_ms) ? p.latency_ms : null,
  }))
}

/** Response time statistics of passing checks (ms). */
export interface LatencyStats {
  min: number | null
  max: number | null
  p95: number | null
  count: number
}

/** min / max / 95th percentile (nearest-rank) over passing checks. */
export function latencyStats(points: readonly MonitorResult[]): LatencyStats {
  const values = toLatencySeries(points)
    .map((d) => d.latency)
    .filter((v): v is number => v !== null)
    .sort((a, b) => a - b)
  if (values.length === 0) return { min: null, max: null, p95: null, count: 0 }
  const rank = Math.max(1, Math.ceil(0.95 * values.length))
  return {
    min: values[0] ?? null,
    max: values[values.length - 1] ?? null,
    p95: values[rank - 1] ?? null,
    count: values.length,
  }
}

/** Latency in ms with a precision that matches its magnitude ("0.42 ms", "12 ms"). */
export function latencyDecimals(ms: number | null | undefined): number {
  if (ms === null || ms === undefined || !Number.isFinite(ms)) return 0
  return Math.abs(ms) < 1 ? 2 : Math.abs(ms) < 10 ? 1 : 0
}
