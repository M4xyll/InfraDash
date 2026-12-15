import { useCallback, useSyncExternalStore } from 'react'

import type { LiveMetrics } from '@/api/types'
import { liveMetricsStore, useLiveMetrics } from '@/lib/realtime'

/**
 * Latest live sample of one asset, read straight from the shared store.
 * Unlike useLiveMetrics(id) it registers no query observer per call, which
 * matters with hundreds of nodes on screen; the page keeps the feed alive
 * once with useLiveMetricsFeed(). Re-renders only when this asset's sample
 * changes (the store keeps references stable per asset).
 */
export function useLiveSample(assetId: string | null): LiveMetrics | null {
  const get = useCallback(
    () => (assetId ? (liveMetricsStore.get(assetId) ?? null) : null),
    [assetId],
  )
  return useSyncExternalStore(liveMetricsStore.subscribe, get, get)
}

/**
 * Seeds the live store (GET /metrics/live, when allowed) and keeps the
 * `metrics` topic subscribed while the canvas is mounted. The id matches no
 * asset on purpose: the page itself never re-renders on metric ticks.
 */
export function useLiveMetricsFeed(): void {
  useLiveMetrics(FEED_ANCHOR)
}

const FEED_ANCHOR = 'topology:feed'
