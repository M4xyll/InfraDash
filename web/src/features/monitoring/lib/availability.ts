import type { MonitorResult, TimeRange } from '@/api/types'
import { TIME_RANGE_SECONDS } from '@/lib/timeRange'

/** up = every check passed, down = at least one failed, empty = no check. */
export type BucketState = 'up' | 'down' | 'empty'

/** One bar of the availability strip. */
export interface AvailabilityBucket {
  /** Epoch ms, inclusive. */
  start: number
  /** Epoch ms, exclusive (the last bucket also includes its end). */
  end: number
  /** Number of result points in the bucket. */
  total: number
  /** Points whose check failed. */
  failed: number
  state: BucketState
  /** Share of passing points (0..100), null without data. */
  uptimePct: number | null
}

/**
 * Bars per range: each bar covers a round duration (1 min, 5 min, 15 min,
 * 2 h, 8 h) and the counts stay below the ≤ 720 points the API returns, so
 * a bar is never thinner than one downsampled point.
 */
export const BUCKETS_PER_RANGE: Record<TimeRange, number> = {
  '1h': 60,
  '6h': 72,
  '24h': 96,
  '7d': 84,
  '30d': 90,
}

export interface BucketOptions {
  /** End of the window (epoch ms), usually when the data was fetched. */
  end: number
  /** Window length in ms. */
  durationMs: number
  /** Number of bars. */
  buckets: number
}

/** Options for a time range ending at `end`. */
export function bucketOptionsFor(range: TimeRange, end: number): BucketOptions {
  return { end, durationMs: TIME_RANGE_SECONDS[range] * 1000, buckets: BUCKETS_PER_RANGE[range] }
}

/**
 * Spreads check results over fixed time buckets (oldest first). Points
 * outside the window or with an invalid timestamp are ignored.
 */
export function bucketResults(
  points: readonly Pick<MonitorResult, 'ts' | 'ok'>[],
  { end, durationMs, buckets }: BucketOptions,
): AvailabilityBucket[] {
  const count = Math.max(1, Math.floor(buckets))
  const size = durationMs / count
  const start = end - durationMs
  const totals = new Array<number>(count).fill(0)
  const failures = new Array<number>(count).fill(0)

  for (const point of points) {
    const t = Date.parse(point.ts)
    if (!Number.isFinite(t) || t < start || t > end) continue
    const index = Math.min(count - 1, Math.floor((t - start) / size))
    totals[index] = (totals[index] ?? 0) + 1
    if (!point.ok) failures[index] = (failures[index] ?? 0) + 1
  }

  return totals.map((total, i) => {
    const failed = failures[i] ?? 0
    return {
      start: start + i * size,
      end: start + (i + 1) * size,
      total,
      failed,
      state: total === 0 ? 'empty' : failed > 0 ? 'down' : 'up',
      uptimePct: total === 0 ? null : ((total - failed) / total) * 100,
    }
  })
}

/** Totals of a strip: overall uptime, and how many bars had failures. */
export interface AvailabilitySummary {
  total: number
  failed: number
  uptimePct: number | null
  downBuckets: number
  emptyBuckets: number
}

/** Aggregates the buckets of a strip. */
export function summarizeBuckets(buckets: readonly AvailabilityBucket[]): AvailabilitySummary {
  let total = 0
  let failed = 0
  let downBuckets = 0
  let emptyBuckets = 0
  for (const b of buckets) {
    total += b.total
    failed += b.failed
    if (b.state === 'down') downBuckets++
    if (b.state === 'empty') emptyBuckets++
  }
  return {
    total,
    failed,
    uptimePct: total === 0 ? null : ((total - failed) / total) * 100,
    downBuckets,
    emptyBuckets,
  }
}
