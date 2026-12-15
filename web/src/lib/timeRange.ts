import type { TimeRange } from '@/api/types'

/** Time ranges accepted by metrics endpoints, in display order. */
export const TIME_RANGES: readonly TimeRange[] = ['1h', '6h', '24h', '7d', '30d']

/** Duration of each range in seconds. */
export const TIME_RANGE_SECONDS: Record<TimeRange, number> = {
  '1h': 3_600,
  '6h': 21_600,
  '24h': 86_400,
  '7d': 604_800,
  '30d': 2_592_000,
}

/** Narrows an arbitrary string (e.g. a URL param) to a TimeRange. */
export function parseTimeRange(
  value: string | null | undefined,
  fallback: TimeRange = '24h',
): TimeRange {
  return (TIME_RANGES as readonly string[]).includes(value ?? '') ? (value as TimeRange) : fallback
}
