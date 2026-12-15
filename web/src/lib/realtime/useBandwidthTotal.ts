import { useEffect, useSyncExternalStore } from 'react'

import type { BandwidthTotal } from '@/api/types'

import { bandwidthTotalStore } from './liveMetricsStore'
import { retainMetricsFeed } from './metricsFeed'

/**
 * Latest total bandwidth (`bandwidth.total`, every 5 s), or null until the
 * first event arrives and whenever the socket is not open. Fall back to the
 * overview or bandwidth summary query in both cases.
 */
export function useBandwidthTotal(): BandwidthTotal | null {
  useEffect(() => retainMetricsFeed(), [])
  return useSyncExternalStore(
    bandwidthTotalStore.subscribe,
    bandwidthTotalStore.get,
    bandwidthTotalStore.get,
  )
}
