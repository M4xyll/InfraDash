import { useMemo } from 'react'

import type { BandwidthHistory, BandwidthPoint, TimeRange } from '@/api/types'
import { useBandwidthTotal } from '@/lib/realtime'
import { TIME_RANGE_SECONDS } from '@/lib/timeRange'

import { useFleetBandwidthHistory } from '../api'
import { mergeSeries, toPoint } from '../lib/bandwidthBuffer'

/** Live samples kept in memory: enough to bridge two history refreshes. */
export const STREAM_WINDOW_MS = 60 * 60_000
/** Spacing of `bandwidth.total` events. */
const EVENT_STEP_MS = 5_000

export interface LiveBandwidthSeries {
  /** History followed by the live samples, oldest first. */
  points: readonly BandwidthPoint[]
  /** Statistics of the history request (null until loaded or without permission). */
  stats: BandwidthHistory['stats'] | null
  /** True while the history loads (never true without metrics:read). */
  loading: boolean
  error: unknown
  refetch: () => void
  /** Whether the caller may read the history (metrics:read). */
  historyAllowed: boolean
}

/**
 * Fleet bandwidth for a chart: the API history for `range`, extended in
 * real time by `bandwidth.total` events. `windowMs` narrows the window (the
 * TV keeps 15 minutes of the 1 h history).
 */
export function useLiveBandwidthSeries(
  range: TimeRange,
  samples: readonly BandwidthPoint[],
  windowMs: number = TIME_RANGE_SECONDS[range] * 1000,
): LiveBandwidthSeries {
  const { query: history, allowed } = useFleetBandwidthHistory(range)
  const latest = useBandwidthTotal()
  const data = history.data
  const points = useMemo(() => {
    const stepMs = data ? Math.max(EVENT_STEP_MS, data.step_seconds * 1000) : EVENT_STEP_MS
    // The store holds the last event even if it arrived before this mount.
    const live = latest ? [...samples, toPoint(latest)] : samples
    return mergeSeries(data?.points ?? [], live, { windowMs, stepMs })
  }, [data, samples, latest, windowMs])

  return {
    points,
    stats: data?.stats ?? null,
    loading: allowed && history.isPending,
    error: history.error,
    refetch: () => void history.refetch(),
    historyAllowed: allowed,
  }
}
