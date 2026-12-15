import type { BandwidthTotal, LiveMetrics } from '@/api/types'

import { realtime } from './client'
import { bandwidthTotalStore, liveMetricsStore } from './liveMetricsStore'
import type { ConnectionState } from './types'

let refs = 0
let unsubscribe: (() => void) | null = null

/**
 * Ref-counted feed from the `metrics` topic into the live stores. However
 * many components display live values, a single handler parses the events.
 * Returns the release function.
 */
export function retainMetricsFeed(): () => void {
  refs++
  if (refs === 1) {
    unsubscribe = realtime.subscribe('metrics', (message) => {
      if (message.event === 'metrics.live') liveMetricsStore.upsert(message.data as LiveMetrics)
      else if (message.event === 'bandwidth.total')
        bandwidthTotalStore.set(message.data as BandwidthTotal)
    })
  }
  let released = false
  return () => {
    if (released) return
    released = true
    refs--
    if (refs === 0) {
      unsubscribe?.()
      unsubscribe = null
    }
  }
}

/**
 * Clears the fleet total whenever the connection is not open. Nothing
 * refreshes it while the socket is down, so consumers would keep showing
 * the last figure as live; with null they fall back to their REST snapshot.
 * Per-asset samples stay: they carry their own timestamp and are re-seeded
 * from GET /metrics/live, not only from events.
 */
export function clearTotalWhenDisconnected(
  connection: {
    subscribeState(listener: () => void): () => void
    getState(): ConnectionState
  },
  store: { clear(): void },
): () => void {
  return connection.subscribeState(() => {
    if (connection.getState() !== 'open') store.clear()
  })
}

clearTotalWhenDisconnected(realtime, bandwidthTotalStore)
