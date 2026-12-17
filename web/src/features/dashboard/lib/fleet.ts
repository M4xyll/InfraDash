import type { AssetStatus, OverviewProblem } from '@/api/types'
import { assetVerdict, monitoredOnly, type NotUpPart, type NotUpStatus } from '@/lib/assetVerdict'
import { toDate } from '@/lib/format'
import { ASSET_STATUS_SEVERITY, type StatusTone } from '@/lib/status'

/**
 * Overall health of the fleet, from the worst asset status. `operational`
 * means every asset is up; `partial` means nothing is down or degraded but
 * some assets are unknown or in maintenance, which must not read as
 * all-clear.
 */
export type FleetHealth = 'empty' | 'operational' | 'partial' | 'degraded' | 'down'

/** Asset counts reduced to what the headline needs. */
export interface FleetSummary {
  total: number
  up: number
  down: number
  degraded: number
  /** Includes assets the per-status counts do not account for. */
  unknown: number
  maintenance: number
  /** Always 0: unmonitored assets are left out of the summary (see `unmonitored`). */
  monitoring_off: number
  /** Assets whose monitoring is off, excluded from every count above. */
  unmonitored: number
  /** Assets that need attention (down + degraded). */
  problems: number
  /** Non-up statuses present, worst first (empty when every asset is up). */
  notUp: NotUpPart[]
  health: FleetHealth
}

const HEALTH_OF_WORST: Record<NotUpStatus, FleetHealth> = {
  down: 'down',
  degraded: 'degraded',
  unknown: 'partial',
  maintenance: 'partial',
  monitoring_off: 'partial',
}

/**
 * Summarises `overview.assets` over the monitored assets only (monitoredOnly).
 * Down wins over degraded; an empty fleet is its own state so the UI can
 * invite the user to add assets instead of claiming that everything is fine,
 * and the fleet is `operational` only when every monitored asset is up (see
 * assetVerdict).
 */
export function summarizeFleet(
  byStatus: Partial<Record<AssetStatus, number>>,
  total: number,
): FleetSummary {
  const monitored = monitoredOnly(byStatus, total)
  const verdict = assetVerdict(monitored.counts, monitored.total)
  const notUp = verdict.kind === 'notAllUp' ? verdict.parts : []
  const of = (status: NotUpStatus) => notUp.find((p) => p.status === status)?.count ?? 0
  const down = of('down')
  const degraded = of('degraded')
  const size = verdict.kind === 'empty' ? 0 : verdict.total
  return {
    total: size,
    up: verdict.kind === 'notAllUp' ? verdict.up : size,
    down,
    degraded,
    unknown: of('unknown'),
    maintenance: of('maintenance'),
    monitoring_off: 0,
    unmonitored: monitored.unmonitored,
    problems: down + degraded,
    notUp,
    health:
      verdict.kind === 'empty'
        ? 'empty'
        : verdict.kind === 'notAllUp'
          ? HEALTH_OF_WORST[verdict.worst.status]
          : 'operational',
  }
}

/** Status tone matching a fleet health (for banners and edge markers). */
export function healthTone(health: FleetHealth): StatusTone {
  switch (health) {
    case 'down':
      return 'down'
    case 'degraded':
      return 'degraded'
    case 'operational':
      return 'up'
    case 'partial':
      return 'unknown'
    case 'empty':
      return 'neutral'
  }
}

/** Seconds elapsed since `since` (0 for missing or future timestamps). */
export function secondsSince(since: string | null | undefined, now: number): number {
  const date = toDate(since)
  if (!date) return 0
  return Math.max(0, Math.floor((now - date.getTime()) / 1000))
}

/**
 * Problems ordered for display: most severe status first (down before
 * degraded), then the longest-running outage first, then by name so the order
 * is stable between refreshes. Problems without a start time sort last within
 * their status.
 */
export function sortProblems(problems: readonly OverviewProblem[]): OverviewProblem[] {
  const startOf = (p: OverviewProblem) => toDate(p.status_changed_at)?.getTime() ?? Infinity
  return [...problems].sort(
    (a, b) =>
      ASSET_STATUS_SEVERITY[a.status] - ASSET_STATUS_SEVERITY[b.status] ||
      startOf(a) - startOf(b) ||
      a.name.localeCompare(b.name),
  )
}

/** Display order of statuses in stacked bars and legends (worst first). */
export const STATUS_BAR_ORDER: readonly AssetStatus[] = [
  'down',
  'degraded',
  'maintenance',
  'monitoring_off',
  'unknown',
  'up',
]
