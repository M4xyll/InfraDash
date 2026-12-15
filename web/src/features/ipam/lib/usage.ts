/**
 * Usage segments of a subnet (assigned / reserved / DHCP / deprecated) for
 * the segmented bars and the donut. Sizes are decimal strings (IPv6 safe),
 * so percentages go through BigInt.
 */
import type { SubnetUsage } from '@/api/types'

import { percentOf, sumCounts, toBigCount, type CountInput } from './bigCount'

export type UsageSegmentKey = 'assigned' | 'reserved' | 'dhcp' | 'deprecated'

/** Display order of the used segments (most "in use" first). */
export const USAGE_SEGMENT_KEYS: readonly UsageSegmentKey[] = [
  'assigned',
  'reserved',
  'dhcp',
  'deprecated',
]

export interface UsageSegment {
  key: UsageSegmentKey
  count: number
  /** Exact share of the subnet (usable size when given), 0..100. */
  pct: number
  /** Share used for drawing: non-zero segments get a visible minimum width. */
  displayPct: number
}

/** Smallest drawn width of a non-empty segment, in percent. */
export const MIN_VISIBLE_PCT = 1.5

type UsageCounts = Pick<SubnetUsage, 'size' | 'assigned' | 'reserved' | 'dhcp'> &
  Partial<Pick<SubnetUsage, 'deprecated'>>

/**
 * Splits a subnet's usage into segments, as shares of `capacity`: pass the
 * subnet's usable size so the bar agrees with `utilization_pct` (a /30 with
 * both hosts assigned is full, not half full); without it, the raw size.
 * Non-empty segments are drawn at least MIN_VISIBLE_PCT wide (a handful of
 * addresses in a /64 would be invisible otherwise); when that inflates the
 * total past the real used share, segments are scaled back so the bar never
 * overflows.
 */
export function usageSegments(usage: UsageCounts, capacity?: CountInput): UsageSegment[] {
  const usable = toBigCount(capacity)
  const whole = usable !== null && usable > 0n ? usable : usage.size
  const raw = USAGE_SEGMENT_KEYS.map((key) => {
    const count = key === 'deprecated' ? (usage.deprecated ?? 0) : usage[key]
    return { key, count, pct: percentOf(count, whole) }
  }).filter((s) => s.count > 0)

  const inflated = raw.map((s) => ({ ...s, displayPct: Math.max(s.pct, MIN_VISIBLE_PCT) }))
  const drawn = inflated.reduce((acc, s) => acc + s.displayPct, 0)
  const realUsed = Math.min(
    100,
    raw.reduce((acc, s) => acc + s.pct, 0),
  )
  const budget = Math.max(realUsed, Math.min(100, drawn))
  const scale = drawn > budget && drawn > 0 ? budget / drawn : 1
  return inflated.map((s) => ({ ...s, displayPct: s.displayPct * scale }))
}

/** Addresses in use (assigned + reserved + DHCP + deprecated) as BigInt. */
export function usedCount(usage: UsageCounts): bigint {
  return sumCounts(usage.assigned, usage.reserved, usage.dhcp, usage.deprecated ?? 0)
}

/** Free addresses, preferring the server's value and falling back to size − used. */
export function freeCount(usage: UsageCounts & { free?: string }): bigint {
  const server = toBigCount(usage.free)
  if (server !== null) return server
  const size = toBigCount(usage.size) ?? 0n
  const used = usedCount(usage)
  return size > used ? size - used : 0n
}
