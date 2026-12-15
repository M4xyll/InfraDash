import type { OverviewProblem } from '@/api/types'

/** Ids of the assets that are down. */
export function downIds(problems: readonly OverviewProblem[]): Set<string> {
  return new Set(problems.filter((p) => p.status === 'down').map((p) => p.id))
}

/**
 * Assets that went down since the previous snapshot. The first snapshot
 * (`previous` null) never counts as new: opening the TV view during an
 * outage must not ring.
 */
export function newOutages(
  previous: ReadonlySet<string> | null,
  problems: readonly OverviewProblem[],
): OverviewProblem[] {
  if (previous === null) return []
  return problems.filter((p) => p.status === 'down' && !previous.has(p.id))
}
