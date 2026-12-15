import { useQuery } from '@tanstack/react-query'
import { useEffect, useSyncExternalStore } from 'react'

import { getAuthMode, subscribeAuthMode } from '@/api/session'
import { meQueryOptions } from '@/features/auth/api'
import { realtime } from '@/lib/realtime/client'
import { bandwidthTotalStore, liveMetricsStore } from '@/lib/realtime/liveMetricsStore'

/**
 * Drives the realtime connection: connected while someone is signed in
 * (session or kiosk token), restarted when the identity or auth mode
 * changes, and nudged when the browser comes back online / visible.
 */
export function RealtimeLifecycle() {
  // Observe Me without triggering a fetch (the guards own that).
  const { data: me } = useQuery({ ...meQueryOptions, enabled: false })
  const mode = useSyncExternalStore(subscribeAuthMode, getAuthMode, getAuthMode)
  const identity = me ? `${mode.kind}:${me.user.id}` : null

  useEffect(() => {
    if (!identity) {
      liveMetricsStore.clear()
      bandwidthTotalStore.clear()
      return
    }
    realtime.start()
    return () => realtime.stop()
  }, [identity])

  useEffect(() => {
    const wake = () => {
      if (document.visibilityState === 'visible') realtime.reconnectNow()
    }
    window.addEventListener('online', wake)
    document.addEventListener('visibilitychange', wake)
    return () => {
      window.removeEventListener('online', wake)
      document.removeEventListener('visibilitychange', wake)
    }
  }, [])
  return null
}
