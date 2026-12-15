import type { AssetStatus } from '@/api/types'

import { STATUS_BAR_ORDER } from './fleet'

/** One non-empty part of a stacked status bar. */
export interface StatusSegment {
  status: AssetStatus
  count: number
  /** Share of the total, 0..1. */
  share: number
}

/** Non-zero statuses in bar order (worst first) with their share of the total. */
export function statusSegments(counts: Partial<Record<AssetStatus, number>>): StatusSegment[] {
  const values = STATUS_BAR_ORDER.map((status) => {
    const raw = counts[status]
    const count = typeof raw === 'number' && Number.isFinite(raw) && raw > 0 ? Math.floor(raw) : 0
    return { status, count }
  })
  const total = values.reduce((sum, v) => sum + v.count, 0)
  if (total === 0) return []
  return values.filter((v) => v.count > 0).map((v) => ({ ...v, share: v.count / total }))
}
