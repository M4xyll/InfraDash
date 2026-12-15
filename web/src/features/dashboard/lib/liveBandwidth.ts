import type { BandwidthPoint, BandwidthTotal, Overview } from '@/api/types'

/** Fleet bandwidth figures shown as "right now". */
export type BandwidthNow = Pick<
  BandwidthTotal,
  'ts' | 'rx_bps' | 'tx_bps' | 'capacity_mbps' | 'usage_pct'
>

/** The overview's bandwidth snapshot, stamped with the time it was generated. */
export function overviewBandwidth(
  overview: Pick<Overview, 'generated_at' | 'bandwidth'> | undefined,
): BandwidthNow | null {
  if (!overview) return null
  const { rx_bps, tx_bps, capacity_mbps, usage_pct } = overview.bandwidth
  return { ts: overview.generated_at, rx_bps, tx_bps, capacity_mbps, usage_pct }
}

/**
 * The newer of the last `bandwidth.total` event and the overview snapshot.
 * The event store is cleared when the socket drops, but it can still hold an
 * old sample (the feed is only read while a live view is mounted), so
 * preferring it blindly could show figures older than the overview.
 */
export function freshestBandwidth(
  latest: BandwidthNow | null,
  snapshot: BandwidthNow | null,
): BandwidthNow | null {
  if (!latest) return snapshot
  if (!snapshot) return latest
  const eventAt = Date.parse(latest.ts)
  const snapshotAt = Date.parse(snapshot.ts)
  if (!Number.isFinite(eventAt)) return snapshot
  return Number.isFinite(snapshotAt) && snapshotAt > eventAt ? snapshot : latest
}

/** A bandwidth reading as a chart point. */
export function nowToPoint(now: BandwidthNow): BandwidthPoint {
  return { ts: now.ts, rx_bps: now.rx_bps, tx_bps: now.tx_bps }
}
