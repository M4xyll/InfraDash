/**
 * Capacity display of a backup target: fill, warning marker and tone.
 * The target's own `warn_threshold_pct` drives the warning (not the global
 * storage threshold); above 95 % a target is critical whatever its setting.
 */
import type { BackupTarget } from '@/api/types'
import type { StatusTone } from '@/lib/status'

export const CRITICAL_PCT = 95

export interface TargetCapacity {
  /** False when the total is unknown (0): the bar shows "no data". */
  known: boolean
  /** Used share, clamped to 0..100 for drawing. */
  fillPct: number
  /** Used share as reported (may exceed 100 with stale numbers). */
  usedPct: number
  /** Position of the warning marker, 0..100. */
  warnPct: number
  tone: StatusTone
  freeBytes: number
}

/** Fill, marker and tone of a target's capacity bar. */
export function targetCapacity(
  target: Pick<BackupTarget, 'total_bytes' | 'used_bytes' | 'warn_threshold_pct'>,
): TargetCapacity {
  const total = Number.isFinite(target.total_bytes) ? Math.max(0, target.total_bytes) : 0
  const used = Number.isFinite(target.used_bytes) ? Math.max(0, target.used_bytes) : 0
  const warnPct = Math.min(100, Math.max(1, target.warn_threshold_pct || 85))
  if (total === 0) {
    return { known: false, fillPct: 0, usedPct: 0, warnPct, tone: 'unknown', freeBytes: 0 }
  }
  const usedPct = (used / total) * 100
  const tone: StatusTone =
    usedPct >= Math.max(CRITICAL_PCT, warnPct) ? 'down' : usedPct >= warnPct ? 'degraded' : 'accent'
  return {
    known: true,
    fillPct: Math.min(100, usedPct),
    usedPct,
    warnPct,
    tone,
    freeBytes: Math.max(0, total - used),
  }
}
