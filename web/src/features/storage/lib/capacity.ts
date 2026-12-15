/**
 * Capacity maths of storage pools: the used / allocated / total visual and
 * the breakdown by pool type. Allocations can exceed the physical total
 * (thin provisioning), so the scale grows to fit the allocated amount and the
 * total becomes a marker inside the bar.
 */
import type { PoolType, StorageSummary } from '@/api/types'

export interface CapacityLayout {
  /** Value at the right end of the bar (max of total and allocated). */
  scale: number
  /** Positions on that scale, in percent (0..100). */
  usedPct: number
  allocatedPct: number
  totalPct: number
  /** Ratios against the physical total, in percent (may exceed 100). */
  usedOfTotal: number | null
  allocatedOfTotal: number | null
  /** Allocated beyond the physical total, in bytes (0 when not overcommitted). */
  overcommitBytes: number
  overcommitted: boolean
  /** Physical free space (never negative). */
  freeBytes: number
}

const pct = (part: number, whole: number) => (whole > 0 ? (part / whole) * 100 : 0)
const clean = (n: number | null | undefined) =>
  typeof n === 'number' && Number.isFinite(n) && n > 0 ? n : 0

/** Lays out used, allocated and total on one shared scale. */
export function capacityLayout(input: {
  total: number | null | undefined
  used: number | null | undefined
  allocated?: number | null
}): CapacityLayout {
  const total = clean(input.total)
  const used = clean(input.used)
  const allocated = clean(input.allocated)
  const scale = Math.max(total, allocated, used)
  return {
    scale,
    usedPct: pct(used, scale),
    allocatedPct: pct(allocated, scale),
    totalPct: pct(total, scale),
    usedOfTotal: total > 0 ? pct(used, total) : null,
    allocatedOfTotal: total > 0 ? pct(allocated, total) : null,
    overcommitBytes: Math.max(0, allocated - total),
    overcommitted: total > 0 && allocated > total,
    freeBytes: Math.max(0, total - used),
  }
}

export interface TypeBreakdownRow {
  type: PoolType
  pools: number
  total: number
  used: number
  /** Used share of this type's capacity, 0..100. */
  usedPct: number
  /** This type's share of all capacity, 0..100. */
  sharePct: number
  /** Bar length relative to the largest type, 0..100. */
  barPct: number
}

/** Rows of the "by type" chart, largest capacity first. */
export function typeBreakdown(byType: StorageSummary['by_type']): TypeBreakdownRow[] {
  const rows = byType.filter((r) => r.pools > 0 || r.total_bytes > 0)
  const grand = rows.reduce((acc, r) => acc + clean(r.total_bytes), 0)
  const largest = rows.reduce((acc, r) => Math.max(acc, clean(r.total_bytes)), 0)
  return rows
    .map((r) => ({
      type: r.type,
      pools: r.pools,
      total: clean(r.total_bytes),
      used: clean(r.used_bytes),
      usedPct: Math.min(100, pct(clean(r.used_bytes), clean(r.total_bytes))),
      sharePct: pct(clean(r.total_bytes), grand),
      barPct: pct(clean(r.total_bytes), largest),
    }))
    .sort((a, b) => b.total - a.total || a.type.localeCompare(b.type))
}
