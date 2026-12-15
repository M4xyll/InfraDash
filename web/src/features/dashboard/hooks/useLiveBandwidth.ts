import { useMemo } from 'react'

import type { Overview } from '@/api/types'
import { useBandwidthTotal } from '@/lib/realtime'

import { freshestBandwidth, overviewBandwidth, type BandwidthNow } from '../lib/liveBandwidth'

/**
 * Fleet bandwidth "right now": the latest `bandwidth.total` event, or the
 * overview snapshot when it is newer (socket down, polling only).
 */
export function useLiveBandwidth(overview: Overview | undefined): BandwidthNow | null {
  const latest = useBandwidthTotal()
  return useMemo(() => freshestBandwidth(latest, overviewBandwidth(overview)), [latest, overview])
}
