import { keepPreviousData, useQuery } from '@tanstack/react-query'

import { api } from '@/api/client'
import { queryRoots } from '@/api/queryKeys'
import type {
  BandwidthHistory,
  BandwidthHistoryParams,
  BandwidthSummary,
  TimeRange,
} from '@/api/types'

/** Query keys of the bandwidth feature (root `bandwidth`). */
export const bandwidthKeys = {
  all: queryRoots.bandwidth,
  summary: () => [...queryRoots.bandwidth, 'summary'] as const,
  /** `assetId` null = total of servers. */
  history: (assetId: string | null, range: TimeRange) =>
    [...queryRoots.bandwidth, 'history', assetId ?? 'total', range] as const,
}

/**
 * `GET /bandwidth/summary`. Live rates come from the realtime feed; this
 * only refreshes the list of assets and their capacities.
 */
export function useBandwidthSummary() {
  return useQuery({
    queryKey: bandwidthKeys.summary(),
    queryFn: ({ signal }) => api.get<BandwidthSummary>('/bandwidth/summary', { signal }),
    refetchInterval: 30_000,
  })
}

/** `GET /bandwidth/history?asset_id&range` (no asset = total of servers). */
export function useBandwidthHistory(
  assetId: string | null,
  range: TimeRange,
  options: { enabled?: boolean; keepPrevious?: boolean } = {},
) {
  const params: BandwidthHistoryParams = { asset_id: assetId ?? undefined, range }
  return useQuery({
    queryKey: bandwidthKeys.history(assetId, range),
    queryFn: ({ signal }) => api.get<BandwidthHistory>('/bandwidth/history', { params, signal }),
    enabled: options.enabled ?? true,
    placeholderData: options.keepPrevious ? keepPreviousData : undefined,
    // Short ranges move quickly; long ranges are hourly rollups.
    refetchInterval: range === '1h' || range === '6h' ? 60_000 : 5 * 60_000,
  })
}
