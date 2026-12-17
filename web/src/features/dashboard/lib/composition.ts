import type { AssetKind, AssetStatus, Overview, OverviewProblem } from '@/api/types'

/** Asset kinds in display order. */
export const ASSET_KINDS: readonly AssetKind[] = ['server', 'vm', 'container']

/** Statuses that `overview.problems` does not list per kind. */
export type UnlistedStatus = 'unknown' | 'maintenance' | 'monitoring_off'
const UNLISTED: readonly UnlistedStatus[] = ['unknown', 'maintenance', 'monitoring_off']

/** Exact per-kind counts of the unlisted statuses, when fetched. */
export type ExactUnlistedCounts = Partial<
  Record<AssetKind, Partial<Record<UnlistedStatus, number>>>
>

/** Status breakdown of one asset kind. */
export interface KindComposition {
  kind: AssetKind
  total: number
  counts: Record<AssetStatus, number>
  /**
   * False when the split between up / unknown / maintenance had to be
   * estimated (the overview only details down and degraded assets per kind).
   */
  exact: boolean
}

/** One exact count the overview cannot answer on its own. */
export interface KindStatusLookup {
  kind: AssetKind
  status: UnlistedStatus
}

type AssetsSummary = Overview['assets']

function problemCounts(problems: readonly OverviewProblem[], kind: AssetKind) {
  let down = 0
  let degraded = 0
  for (const p of problems) {
    if (p.kind !== kind) continue
    if (p.status === 'down') down++
    else if (p.status === 'degraded') degraded++
  }
  return { down, degraded }
}

/** Per kind: listed down/degraded, and the remaining assets to split. */
function baseline(assets: AssetsSummary, problems: readonly OverviewProblem[]) {
  return ASSET_KINDS.map((kind) => {
    const total = Math.max(0, assets.by_kind[kind] ?? 0)
    const listed = problemCounts(problems, kind)
    const down = Math.min(total, listed.down)
    const degraded = Math.min(total - down, listed.degraded)
    return { kind, total, down, degraded, residual: total - down - degraded }
  })
}

/**
 * Lookups needed to split unknown/maintenance assets per kind exactly. Empty
 * when the overview already settles it: no such assets, or a single kind
 * that can hold them.
 */
export function unlistedLookups(
  assets: AssetsSummary,
  problems: readonly OverviewProblem[],
): KindStatusLookup[] {
  const candidates = baseline(assets, problems).filter((b) => b.residual > 0)
  if (candidates.length < 2) return []
  return UNLISTED.filter((status) => (assets.by_status[status] ?? 0) > 0).flatMap((status) =>
    candidates.map((b) => ({ kind: b.kind, status })),
  )
}

/**
 * Largest-remainder split of `amount` across `capacities`, proportional to
 * each capacity and never exceeding it.
 */
export function proportionalSplit(amount: number, capacities: readonly number[]): number[] {
  const capacity = capacities.reduce((sum, c) => sum + c, 0)
  const target = Math.min(Math.max(0, amount), capacity)
  if (target === 0 || capacity === 0) return capacities.map(() => 0)
  const raw = capacities.map((c) => (c / capacity) * target)
  const result = raw.map(Math.floor)
  let left = target - result.reduce((sum, v) => sum + v, 0)
  const order = raw
    .map((v, i) => ({ i, frac: v - Math.floor(v) }))
    .sort((a, b) => b.frac - a.frac || a.i - b.i)
  for (const { i } of order) {
    if (left <= 0) break
    if ((result[i] ?? 0) < (capacities[i] ?? 0)) {
      result[i] = (result[i] ?? 0) + 1
      left--
    }
  }
  return result
}

/**
 * Servers / VMs / containers × status. Down and degraded come from
 * `overview.problems`; unknown and maintenance come from `exact` lookups when
 * available, are deduced when only one kind can hold them, and are otherwise
 * estimated proportionally (flagged with `exact: false`).
 */
export function composeByKind(
  assets: AssetsSummary,
  problems: readonly OverviewProblem[],
  exact: ExactUnlistedCounts = {},
): KindComposition[] {
  const base = baseline(assets, problems)
  const remaining = base.map((b) => b.residual)
  const unlisted = base.map(() => ({ unknown: 0, maintenance: 0, monitoring_off: 0 }))
  const inexact = new Set<AssetKind>()
  const holders = base.filter((b) => b.residual > 0)

  for (const status of UNLISTED) {
    const globalCount = Math.max(0, assets.by_status[status] ?? 0)
    if (globalCount === 0) continue
    const known = holders.every((b) => typeof exact[b.kind]?.[status] === 'number')
    if (holders.length > 1 && known) {
      base.forEach((b, i) => {
        const value = Math.min(remaining[i] ?? 0, Math.max(0, exact[b.kind]?.[status] ?? 0))
        unlisted[i]![status] = value
        remaining[i] = (remaining[i] ?? 0) - value
      })
      continue
    }
    const split = proportionalSplit(globalCount, remaining)
    split.forEach((value, i) => {
      unlisted[i]![status] = value
      remaining[i] = (remaining[i] ?? 0) - value
    })
    if (holders.length > 1) holders.forEach((b) => inexact.add(b.kind))
  }

  return base.map((b, i) => ({
    kind: b.kind,
    total: b.total,
    exact: !inexact.has(b.kind),
    counts: {
      down: b.down,
      degraded: b.degraded,
      unknown: unlisted[i]!.unknown,
      maintenance: unlisted[i]!.maintenance,
      monitoring_off: unlisted[i]!.monitoring_off,
      up: Math.max(0, remaining[i] ?? 0),
    },
  }))
}
