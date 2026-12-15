import type { AssetKind, AssetListParams, AssetSort, AssetStatus, Source } from '@/api/types'
import { ASSET_STATUSES } from '@/lib/status'

import { SOURCES } from './kinds'

/** URL-backed filters of the asset lists (useListParams `filters`). */
export const LIST_FILTERS = ['status', 'location_id', 'tag', 'source'] as const

export type ListFilterKey = (typeof LIST_FILTERS)[number]

/** Sort values accepted by GET /assets (docs/api.md §3). */
export const ASSET_SORTS: readonly AssetSort[] = [
  'name',
  '-name',
  'status',
  '-status',
  'created_at',
  '-created_at',
  'kind',
]

/** Default sort of the lists. */
export const DEFAULT_ASSET_SORT: AssetSort = 'name'

/** Narrows a URL value to an asset status (null when absent or unknown). */
export function parseStatus(value: string | null | undefined): AssetStatus | null {
  return (ASSET_STATUSES as readonly string[]).includes(value ?? '') ? (value as AssetStatus) : null
}

/** Narrows a URL value to a source (null when absent or unknown). */
export function parseSource(value: string | null | undefined): Source | null {
  return (SOURCES as readonly string[]).includes(value ?? '') ? (value as Source) : null
}

/** Narrows a URL value to an accepted sort (default when absent or unknown). */
export function parseSort(value: string | null | undefined): AssetSort {
  return (ASSET_SORTS as readonly string[]).includes(value ?? '')
    ? (value as AssetSort)
    : DEFAULT_ASSET_SORT
}

/** Raw list state as kept in the URL by useListParams. */
export interface RawListState {
  q: string
  sort: string | undefined
  limit: number
  offset: number
  filters: Partial<Record<ListFilterKey, string | undefined>>
}

/**
 * GET /assets query of a list page. Hand-edited URLs never reach the server
 * with invalid enums (they would answer 422): unknown values are dropped.
 */
export function toAssetListParams(kind: AssetKind, state: RawListState): AssetListParams {
  const params: AssetListParams = {
    kind,
    sort: parseSort(state.sort),
    limit: state.limit,
    offset: state.offset,
  }
  const q = state.q.trim()
  if (q) params.q = q
  const status = parseStatus(state.filters.status)
  if (status) params.status = status
  const source = parseSource(state.filters.source)
  if (source) params.source = source
  const location = state.filters.location_id?.trim()
  if (location) params.location_id = location
  const tag = state.filters.tag?.trim()
  if (tag) params.tag = tag
  return params
}
