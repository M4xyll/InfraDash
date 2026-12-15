import { useState } from 'react'

import type { BandwidthPoint } from '@/api/types'
import { useRealtimeStatus, useRealtimeTypedEvent } from '@/lib/realtime'

import { appendSample, toPoint } from '../lib/bandwidthBuffer'
import { nowToPoint, type BandwidthNow } from '../lib/liveBandwidth'

/**
 * Rolling buffer of the `bandwidth.total` events (every 5 s) received while
 * mounted, newest last, limited to `windowMs`. While the socket is not open,
 * each new `fallback` reading (the overview snapshot, refreshed every 30 s)
 * is appended instead, so charts keep moving on polling alone.
 */
export function useBandwidthStream(
  windowMs: number,
  fallback: BandwidthNow | null = null,
): readonly BandwidthPoint[] {
  const [samples, setSamples] = useState<readonly BandwidthPoint[]>([])
  const [lastFallback, setLastFallback] = useState<string | null>(null)
  const socket = useRealtimeStatus()

  // Adjusting state while rendering (not in an effect) avoids a second paint.
  if (fallback && socket !== 'open' && fallback.ts !== lastFallback) {
    setLastFallback(fallback.ts)
    setSamples((buffer) => appendSample(buffer, nowToPoint(fallback), { windowMs }))
  }

  useRealtimeTypedEvent('bandwidth.total', 'metrics', (data) => {
    setSamples((buffer) => appendSample(buffer, toPoint(data), { windowMs }))
  })
  return samples
}
