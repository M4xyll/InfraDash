import {
  keepPreviousData,
  useMutation,
  useQuery,
  useQueryClient,
  type QueryClient,
} from '@tanstack/react-query'

import { api } from '@/api/client'
import { queryRoots } from '@/api/queryKeys'
import type {
  Asset,
  AssetDetail,
  AssetListParams,
  AssetTagCount,
  AssetTree,
  AssetTreeParams,
  CreateAssetRequest,
  CreateLocationRequest,
  Items,
  List,
  Location,
  LocationListParams,
  UpdateAssetRequest,
  UpdateLocationRequest,
} from '@/api/types'

/**
 * Query keys of the inventory feature. Every key starts with a root of
 * `queryRoots` so realtime `inventory` / `status` events refresh them.
 */
export const assetKeys = {
  all: queryRoots.assets,
  lists: () => [...queryRoots.assets, 'list'] as const,
  list: (params: AssetListParams) => [...queryRoots.assets, 'list', params] as const,
  detail: (id: string) => [...queryRoots.assets, 'detail', id] as const,
  tree: (params: AssetTreeParams) => [...queryRoots.assets, 'tree', params] as const,
  tags: () => [...queryRoots.assets, 'tags'] as const,
}

/** Query keys of locations. */
export const locationKeys = {
  all: queryRoots.locations,
  list: (params: LocationListParams) => [...queryRoots.locations, 'list', params] as const,
}

/** Roots touched by any inventory mutation (counts, graph, dashboard). */
function invalidateInventory(queryClient: QueryClient): void {
  for (const root of [
    queryRoots.assets,
    queryRoots.topology,
    queryRoots.overview,
    queryRoots.locations,
  ]) {
    void queryClient.invalidateQueries({ queryKey: root })
  }
}

/** `GET /assets` (server-side filters, sort and pagination). */
export function useAssetList(params: AssetListParams, options: { enabled?: boolean } = {}) {
  return useQuery({
    queryKey: assetKeys.list(params),
    queryFn: ({ signal }) => api.get<List<Asset>>('/assets', { params, signal }),
    placeholderData: keepPreviousData,
    enabled: options.enabled ?? true,
  })
}

/** `GET /assets/{id}`. */
export function useAssetDetail(id: string | undefined) {
  return useQuery({
    queryKey: assetKeys.detail(id ?? ''),
    queryFn: ({ signal }) => api.get<AssetDetail>(`/assets/${id ?? ''}`, { signal }),
    enabled: Boolean(id),
  })
}

/** `GET /assets/tree`. */
export function useAssetTree(params: AssetTreeParams, options: { enabled?: boolean } = {}) {
  return useQuery({
    queryKey: assetKeys.tree(params),
    queryFn: ({ signal }) => api.get<AssetTree>('/assets/tree', { params, signal }),
    placeholderData: keepPreviousData,
    enabled: options.enabled ?? true,
  })
}

/** `GET /assets/tags` (tag filter and form suggestions). */
export function useAssetTags() {
  return useQuery({
    queryKey: assetKeys.tags(),
    queryFn: ({ signal }) => api.get<Items<AssetTagCount>>('/assets/tags', { signal }),
    staleTime: 60_000,
    select: (data) => data.items,
  })
}

/** `POST /assets`. Errors are shown inside the form. */
export function useCreateAsset() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (body: CreateAssetRequest) => api.post<Asset>('/assets', body),
    meta: { errorToast: false },
    onSuccess: () => invalidateInventory(queryClient),
  })
}

/** `PATCH /assets/{id}`. Errors are shown inside the form. */
export function useUpdateAsset() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: ({ id, body }: { id: string; body: UpdateAssetRequest }) =>
      api.patch<Asset>(`/assets/${id}`, body),
    meta: { errorToast: false },
    onSuccess: () => invalidateInventory(queryClient),
  })
}

type ListSnapshot = [readonly unknown[], List<Asset> | undefined][]

/**
 * Maintenance toggle with an optimistic update of the detail and every
 * cached list, rolled back when the server refuses.
 */
export function useSetMaintenance() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: ({ id, maintenance }: { id: string; maintenance: boolean }) =>
      api.patch<Asset>(`/assets/${id}`, { maintenance } satisfies UpdateAssetRequest),
    onMutate: async ({ id, maintenance }) => {
      await queryClient.cancelQueries({ queryKey: assetKeys.detail(id) })
      await queryClient.cancelQueries({ queryKey: assetKeys.lists() })
      const detail = queryClient.getQueryData<AssetDetail>(assetKeys.detail(id))
      const lists: ListSnapshot = queryClient.getQueriesData<List<Asset>>({
        queryKey: assetKeys.lists(),
      })
      const patch = <T extends Asset>(a: T): T =>
        a.id === id ? { ...a, maintenance, status: maintenance ? 'maintenance' : a.status } : a
      if (detail) queryClient.setQueryData(assetKeys.detail(id), patch(detail))
      queryClient.setQueriesData<List<Asset>>({ queryKey: assetKeys.lists() }, (old) =>
        old ? { ...old, items: old.items.map(patch) } : old,
      )
      return { detail, lists }
    },
    onError: (_error, { id }, context) => {
      if (!context) return
      if (context.detail) queryClient.setQueryData(assetKeys.detail(id), context.detail)
      for (const [key, data] of context.lists) queryClient.setQueryData(key, data)
    },
    onSettled: () => invalidateInventory(queryClient),
  })
}

/**
 * Monitoring toggle with an optimistic update of the detail and every cached
 * list, rolled back when the server refuses. Disabling gives the asset the
 * neutral `monitoring_off` status; re-enabling keeps the server-computed
 * status, optimistically shown as unknown until the engine answers.
 */
export function useSetMonitoring() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: ({ id, monitoring }: { id: string; monitoring: boolean }) =>
      api.patch<Asset>(`/assets/${id}`, { monitoring } satisfies UpdateAssetRequest),
    onMutate: async ({ id, monitoring }) => {
      await queryClient.cancelQueries({ queryKey: assetKeys.detail(id) })
      await queryClient.cancelQueries({ queryKey: assetKeys.lists() })
      const detail = queryClient.getQueryData<AssetDetail>(assetKeys.detail(id))
      const lists: ListSnapshot = queryClient.getQueriesData<List<Asset>>({
        queryKey: assetKeys.lists(),
      })
      const patch = <T extends Asset>(a: T): T =>
        a.id === id
          ? {
              ...a,
              monitoring,
              status: monitoring
                ? a.status === 'monitoring_off'
                  ? 'unknown'
                  : a.status
                : 'monitoring_off',
            }
          : a
      if (detail) queryClient.setQueryData(assetKeys.detail(id), patch(detail))
      queryClient.setQueriesData<List<Asset>>({ queryKey: assetKeys.lists() }, (old) =>
        old ? { ...old, items: old.items.map(patch) } : old,
      )
      return { detail, lists }
    },
    onError: (_error, { id }, context) => {
      if (!context) return
      if (context.detail) queryClient.setQueryData(assetKeys.detail(id), context.detail)
      for (const [key, data] of context.lists) queryClient.setQueryData(key, data)
    },
    onSettled: () => invalidateInventory(queryClient),
  })
}

/** `DELETE /assets/{id}` (cascades children, frees IPs). */
export function useDeleteAsset() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (id: string) => api.delete(`/assets/${id}`),
    onSuccess: (_data, id) => {
      queryClient.removeQueries({ queryKey: assetKeys.detail(id), exact: true })
      invalidateInventory(queryClient)
      // Freed IPs, orphaned monitors and storage allocations change too.
      for (const root of [queryRoots.ipam, queryRoots.monitors, queryRoots.storage]) {
        void queryClient.invalidateQueries({ queryKey: root })
      }
    },
  })
}

/** `GET /locations`. */
export function useLocations(params: LocationListParams) {
  return useQuery({
    queryKey: locationKeys.list(params),
    queryFn: ({ signal }) => api.get<List<Location>>('/locations', { params, signal }),
    placeholderData: keepPreviousData,
  })
}

/** `POST /locations`. Errors are shown inside the form. */
export function useCreateLocation() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (body: CreateLocationRequest) => api.post<Location>('/locations', body),
    meta: { errorToast: false },
    onSuccess: () => void queryClient.invalidateQueries({ queryKey: locationKeys.all }),
  })
}

/** `PATCH /locations/{id}`. Errors are shown inside the form. */
export function useUpdateLocation() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: ({ id, body }: { id: string; body: UpdateLocationRequest }) =>
      api.patch<Location>(`/locations/${id}`, body),
    meta: { errorToast: false },
    onSuccess: () => invalidateInventory(queryClient),
  })
}

/** `DELETE /locations/{id}` (assets keep `location_id = null`). */
export function useDeleteLocation() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (id: string) => api.delete(`/locations/${id}`),
    onSuccess: () => invalidateInventory(queryClient),
  })
}
