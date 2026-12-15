import type { Monitor } from '@/api/types'
import { EMPTY_VALUE, formatNumber } from '@/lib/format'
import type { StatusTone } from '@/lib/status'

import { latencyDecimals } from './latency'

/** "12 ms", "0.42 ms" (precision follows the magnitude); "—" when unknown. */
export function formatLatency(ms: number | null | undefined): string {
  if (ms === null || ms === undefined || !Number.isFinite(ms)) return EMPTY_VALUE
  return `${formatNumber(ms, { decimals: latencyDecimals(ms) })}\u00a0ms`
}

/**
 * Tone of an uptime percentage. Only shortfalls are coloured: a wall of
 * green numbers would hide the one that matters.
 */
export function uptimeTone(pct: number | null | undefined): StatusTone {
  if (pct === null || pct === undefined || !Number.isFinite(pct)) return 'neutral'
  if (pct < 95) return 'down'
  if (pct < 99.5) return 'degraded'
  return 'neutral'
}

/** What the monitor probes: "db.lan:5432" for TCP, the URL or host otherwise. */
export function monitorEndpoint(monitor: Pick<Monitor, 'type' | 'target' | 'port'>): string {
  if (monitor.type !== 'tcp' || monitor.port === null) return monitor.target
  // IPv6 literals need brackets before a port.
  const host = monitor.target.includes(':') ? `[${monitor.target}]` : monitor.target
  return `${host}:${monitor.port}`
}
