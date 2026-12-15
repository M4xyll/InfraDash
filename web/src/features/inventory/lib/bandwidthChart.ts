import type { BandwidthHistory } from '@/api/types'

/**
 * Share of the capacity the peak must reach before the capacity line is
 * drawn: below it the line would squash the traffic into a flat band at the
 * bottom of the chart, so the capacity is shown as text instead.
 */
export const CAPACITY_LINE_THRESHOLD = 0.4

/** True when the capacity reference line helps reading the bandwidth chart. */
export function showCapacityLine(
  stats: Pick<BandwidthHistory['stats'], 'rx_max' | 'tx_max'> | undefined,
  capacityMbps: number | null,
): boolean {
  if (!stats || capacityMbps === null || capacityMbps <= 0) return false
  const peak = Math.max(stats.rx_max, stats.tx_max)
  return peak >= capacityMbps * 1_000_000 * CAPACITY_LINE_THRESHOLD
}
