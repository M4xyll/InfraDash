import { useState } from 'react'

import type { BandwidthPoint, BandwidthTotal } from '@/api/types'
import { useNow } from '@/lib/hooks/useNow'

import { LIVE_WINDOW_MS, mergeSeed, pushSample, type RatePoint } from '../lib/rollingBuffer'

/**
 * Last 10 minutes of total bandwidth: seeded once with recent history, then
 * extended by each live `bandwidth.total` value. State is derived during
 * render (no effect), the documented pattern for reacting to new props.
 */
export function useRollingBandwidth(
  total: BandwidthTotal | null,
  seed: readonly BandwidthPoint[] | undefined,
): readonly RatePoint[] {
  const [buffer, setBuffer] = useState<readonly RatePoint[]>([])
  const [lastTs, setLastTs] = useState<string | null>(null)
  const [seeded, setSeeded] = useState(false)
  const now = useNow(5_000)

  let next = buffer
  if (seed && !seeded) {
    setSeeded(true)
    next = mergeSeed(seed, next, now, LIVE_WINDOW_MS)
  }
  if (total && total.ts !== lastTs) {
    setLastTs(total.ts)
    next = pushSample(next, total, LIVE_WINDOW_MS)
  }
  if (next !== buffer) setBuffer(next)
  return next
}
