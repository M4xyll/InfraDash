import type { AssetStatus } from '@/api/types'

/** Statuses other than up, worst first: the order a verdict lists them in. */
export const NOT_UP_STATUSES = [
  'down',
  'degraded',
  'unknown',
  'maintenance',
  'monitoring_off',
] as const satisfies readonly AssetStatus[]

export type NotUpStatus = (typeof NOT_UP_STATUSES)[number]

/** How many assets are in one non-up status. */
export interface NotUpPart {
  status: NotUpStatus
  count: number
}

/**
 * What a status summary may claim about a group of assets.
 *
 * - `empty`: no asset at all (invite to add some, never "all is well");
 * - `allUp`: every asset is up, the only state that may be worded as all-clear;
 * - `noOutage`: nothing is down or degraded, but the up / unknown /
 *   maintenance split is an estimate, so "all up" cannot be claimed;
 * - `notAllUp`: the non-up statuses present, worst first (never empty).
 */
export type AssetVerdict =
  | { kind: 'empty' }
  | { kind: 'allUp'; total: number }
  | { kind: 'noOutage'; total: number }
  | { kind: 'notAllUp'; total: number; up: number; parts: NotUpPart[]; worst: NotUpPart }

const clean = (value: number | undefined): number =>
  typeof value === 'number' && Number.isFinite(value) && value > 0 ? Math.floor(value) : 0

/**
 * Decides between all-clear and the list of non-up statuses. Only
 * `up === total` is all-clear: down and degraded are not the only reasons a
 * fleet is not fully up, and an asset that never reported (unknown) must not
 * hide behind an "all up" headline. Assets the counts do not account for
 * (total larger than their sum) have no known status and count as unknown.
 * Pass `exact: false` when the counts are estimated.
 */
export function assetVerdict(
  counts: Partial<Record<AssetStatus, number>>,
  total: number,
  options: { exact?: boolean } = {},
): AssetVerdict {
  const up = clean(counts.up)
  const notUp: NotUpPart[] = NOT_UP_STATUSES.map((status) => ({
    status,
    count: clean(counts[status]),
  }))
  const listed = notUp.reduce((sum, p) => sum + p.count, up)
  const size = Math.max(clean(total), listed)
  if (size === 0) return { kind: 'empty' }

  const unaccounted = size - listed
  if (unaccounted > 0) {
    const unknown = notUp.find((p) => p.status === 'unknown')
    if (unknown) unknown.count += unaccounted
  }
  if (up === size) {
    return options.exact === false
      ? { kind: 'noOutage', total: size }
      : { kind: 'allUp', total: size }
  }
  const parts = notUp.filter((p) => p.count > 0)
  // up < size, so at least one non-up part holds the difference.
  return { kind: 'notAllUp', total: size, up, parts, worst: parts[0]! }
}
