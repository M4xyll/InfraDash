import type { BandwidthAsset, BandwidthStats, LiveMetrics } from '@/api/types'

/** Capacities are entered in Mbps; rates are bits per second. */
export const BPS_PER_MBPS = 1_000_000

/** Usage of a link: the busiest direction against the capacity (as the server computes it). */
export function usagePct(
  rxBps: number,
  txBps: number,
  capacityMbps: number | null | undefined,
): number | null {
  if (!capacityMbps || capacityMbps <= 0) return null
  return (Math.max(rxBps, txBps) / (capacityMbps * BPS_PER_MBPS)) * 100
}

/** Share of the capacity used by one direction, null without a capacity. */
export function directionPct(
  bps: number | null | undefined,
  capacityMbps: number | null | undefined,
): number | null {
  if (bps === null || bps === undefined || !capacityMbps || capacityMbps <= 0) return null
  return (bps / (capacityMbps * BPS_PER_MBPS)) * 100
}

/** A row of the per-asset table, with live rates applied. */
export interface AssetRateRow extends BandwidthAsset {
  /** True when the rates come from a live sample newer than the summary. */
  live: boolean
}

/**
 * Overlays the latest live samples on the summary rows: the summary is
 * fetched every 30 s, live samples arrive every few seconds.
 */
export function withLiveRates(
  assets: readonly BandwidthAsset[],
  live: ReadonlyMap<string, LiveMetrics>,
  summaryTs: string,
): AssetRateRow[] {
  const base = Date.parse(summaryTs)
  return assets.map((asset) => {
    const sample = live.get(asset.asset.id)
    const fresh =
      sample !== undefined &&
      sample.net_rx_bps !== null &&
      sample.net_tx_bps !== null &&
      (!Number.isFinite(base) || Date.parse(sample.ts) > base)
    if (!fresh) return { ...asset, live: false }
    const rx = sample.net_rx_bps ?? asset.rx_bps
    const tx = sample.net_tx_bps ?? asset.tx_bps
    return {
      ...asset,
      rx_bps: rx,
      tx_bps: tx,
      usage_pct: usagePct(rx, tx, asset.capacity_mbps),
      live: true,
    }
  })
}

/** The 95th percentile line: the busier direction (what transit providers bill). */
export function p95Reference(
  stats: BandwidthStats | undefined,
): { bps: number; direction: 'rx' | 'tx' } | null {
  if (!stats) return null
  const { rx_p95: rx, tx_p95: tx } = stats
  if (!(rx > 0) && !(tx > 0)) return null
  return rx >= tx ? { bps: rx, direction: 'rx' } : { bps: tx, direction: 'tx' }
}

/**
 * Draw the capacity line only when traffic reaches a quarter of it:
 * otherwise the y-axis stretches to the capacity and flattens the curves.
 */
export function showCapacityLine(maxBps: number, capacityMbps: number | null | undefined): boolean {
  if (!capacityMbps || capacityMbps <= 0) return false
  return maxBps >= 0.25 * capacityMbps * BPS_PER_MBPS
}

/** Highest rx or tx of a series. */
export function peakOf(points: readonly { rx_bps: number; tx_bps: number }[]): number {
  let max = 0
  for (const p of points) max = Math.max(max, p.rx_bps, p.tx_bps)
  return max
}
