/**
 * Fleet-level backup figures computed from the target list (the page already
 * loads every target, so no extra request is needed for the headline tiles).
 */
import type { BackupTarget } from '@/api/types'

export interface BackupTotals {
  targets: number
  /** Targets whose capacity is known (total > 0): only they count in the sums. */
  measured: number
  totalBytes: number
  usedBytes: number
  freeBytes: number
  /** Used share of the measured capacity, null when nothing is measured. */
  usagePct: number | null
  jobs: number
  failedJobs: number
  /** Targets at or above their own warning threshold. */
  targetsAboveThreshold: number
}

/** Sums capacity and job counters over `targets`. */
export function summarizeTargets(targets: readonly BackupTarget[]): BackupTotals {
  let measured = 0
  let totalBytes = 0
  let usedBytes = 0
  let jobs = 0
  let failedJobs = 0
  let targetsAboveThreshold = 0
  for (const target of targets) {
    jobs += Math.max(0, target.jobs_count)
    failedJobs += Math.max(0, target.failed_jobs)
    if (target.total_bytes <= 0) continue
    measured++
    totalBytes += target.total_bytes
    // Stale agent numbers can briefly report more used than total: cap per target.
    usedBytes += Math.min(Math.max(0, target.used_bytes), target.total_bytes)
    if ((target.used_bytes / target.total_bytes) * 100 >= target.warn_threshold_pct) {
      targetsAboveThreshold++
    }
  }
  return {
    targets: targets.length,
    measured,
    totalBytes,
    usedBytes,
    freeBytes: Math.max(0, totalBytes - usedBytes),
    usagePct: totalBytes > 0 ? (usedBytes / totalBytes) * 100 : null,
    jobs,
    failedJobs,
    targetsAboveThreshold,
  }
}

/** Targets in display order: by name, case and accent insensitive. */
export function sortTargets(targets: readonly BackupTarget[]): BackupTarget[] {
  return [...targets].sort((a, b) =>
    a.name.localeCompare(b.name, undefined, { sensitivity: 'base', numeric: true }),
  )
}
