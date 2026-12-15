import { useQuery } from '@tanstack/react-query'
import { useCallback, useEffect, useSyncExternalStore } from 'react'

import { api } from '@/api/client'
import { queryKeys } from '@/api/queryKeys'
import type { Items, LiveMetrics } from '@/api/types'
import { usePermission } from '@/lib/hooks/usePermission'
import { PERMISSIONS } from '@/lib/permissions'

import { liveMetricsStore } from './liveMetricsStore'
import { retainMetricsFeed } from './metricsFeed'

/** Seeds the store once (deduplicated by React Query) when allowed. */
function useSeedLiveMetrics(): void {
  const canRead = usePermission(PERMISSIONS.metricsRead)
  const { data } = useQuery({
    queryKey: queryKeys.liveMetrics,
    queryFn: ({ signal }) => api.get<Items<LiveMetrics>>('/metrics/live', { signal }),
    enabled: canRead,
    staleTime: 60_000,
    refetchOnWindowFocus: false,
  })
  useEffect(() => {
    if (data) liveMetricsStore.seed(data.items)
  }, [data])
}

/** Keeps the `metrics` topic subscribed while mounted. */
function useMetricsFeed(): void {
  useEffect(() => retainMetricsFeed(), [])
}

/**
 * Live metrics from the realtime feed (seeded by GET /metrics/live).
 *  - `useLiveMetrics(assetId)` → latest sample of one asset, or null;
 *  - `useLiveMetrics()` → ReadonlyMap of every asset's latest sample.
 */
export function useLiveMetrics(assetId: string): LiveMetrics | null
export function useLiveMetrics(): ReadonlyMap<string, LiveMetrics>
export function useLiveMetrics(
  assetId?: string,
): LiveMetrics | null | ReadonlyMap<string, LiveMetrics> {
  useSeedLiveMetrics()
  useMetricsFeed()
  const getSnapshot = useCallback(
    () =>
      assetId === undefined ? liveMetricsStore.getAll() : (liveMetricsStore.get(assetId) ?? null),
    [assetId],
  )
  return useSyncExternalStore(liveMetricsStore.subscribe, getSnapshot, getSnapshot)
}
