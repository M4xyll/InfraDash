import type { MetricPoint } from '@/api/types'

import { ratioPct } from './format'

/** One point of the asset metric charts, with ratios precomputed. */
export interface MetricChartPoint {
  ts: string
  cpu_pct: number | null
  mem_pct: number | null
  disk_pct: number | null
  mem_used: number | null
  load1: number | null
  net_rx_bps: number | null
  net_tx_bps: number | null
}

/** Chart rows from GET /metrics/assets/{id} points (memory and disk as percentages). */
export function toMetricChartPoints(points: readonly MetricPoint[]): MetricChartPoint[] {
  return points.map((p) => ({
    ts: p.ts,
    cpu_pct: p.cpu_pct,
    mem_pct: ratioPct(p.mem_used, p.mem_total),
    disk_pct: ratioPct(p.disk_used, p.disk_total),
    mem_used: p.mem_used,
    load1: p.load1,
    net_rx_bps: p.net_rx_bps,
    net_tx_bps: p.net_tx_bps,
  }))
}

/** True when at least one point carries a value for `key` (hides empty charts). */
export function hasSeries(points: readonly MetricChartPoint[], key: keyof MetricChartPoint) {
  return points.some((p) => p[key] !== null && p[key] !== undefined)
}

/** Latest non-null memory total of the series (memory chart subtitle). */
export function latestMemoryTotal(points: readonly MetricPoint[]): number | null {
  for (let i = points.length - 1; i >= 0; i--) {
    const total = points[i]?.mem_total
    if (total !== null && total !== undefined && total > 0) return total
  }
  return null
}
