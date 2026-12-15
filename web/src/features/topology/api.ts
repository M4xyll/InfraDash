import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'

import { api } from '@/api/client'
import { queryRoots } from '@/api/queryKeys'
import type {
  Items,
  List,
  Location,
  SaveTopologyLayoutRequest,
  TopologyGraph,
  TopologyGraphParams,
  TopologyLayout,
} from '@/api/types'

/**
 * Query keys of the topology feature, under the `topology` root. The realtime
 * `inventory` topic refreshes the `['topology', 'graph']` prefix only
 * (lib/realtime/invalidation.ts), so keep that prefix when changing `graph`.
 */
export const topologyKeys = {
  all: queryRoots.topology,
  graph: (params: TopologyGraphParams) => [...queryRoots.topology, 'graph', params] as const,
  layouts: () => [...queryRoots.topology, 'layouts'] as const,
  /** Location filter options (same shape as the inventory list key). */
  locations: () => [...queryRoots.locations, 'list', { limit: 500 }] as const,
}

/** `GET /topology/graph`. Keeps the previous graph while filters change. */
export function useTopologyGraph(params: TopologyGraphParams) {
  return useQuery({
    queryKey: topologyKeys.graph(params),
    queryFn: ({ signal }) => api.get<TopologyGraph>('/topology/graph', { params, signal }),
    placeholderData: keepPreviousData,
    staleTime: 30_000,
  })
}

/** `GET /topology/layouts`. */
export function useTopologyLayouts() {
  return useQuery({
    queryKey: topologyKeys.layouts(),
    queryFn: ({ signal }) => api.get<Items<TopologyLayout>>('/topology/layouts', { signal }),
    select: (data) => data.items,
    staleTime: 60_000,
  })
}

/** `GET /locations` for the location filter (needs assets:read). */
export function useLocationOptions(enabled: boolean) {
  return useQuery({
    queryKey: topologyKeys.locations(),
    queryFn: ({ signal }) =>
      api.get<List<Location>>('/locations', { params: { limit: 500 }, signal }),
    select: (data) => data.items,
    enabled,
    staleTime: 60_000,
  })
}

/** Writes a layout into the cached list (and clears other defaults when needed). */
function upsertLayout(items: TopologyLayout[] | undefined, layout: TopologyLayout) {
  const list = items ?? []
  const others = list
    .filter((l) => l.id !== layout.id)
    .map((l) => (layout.is_default && l.is_default ? { ...l, is_default: false } : l))
  const index = list.findIndex((l) => l.id === layout.id)
  const next = [...others]
  next.splice(index === -1 ? next.length : index, 0, layout)
  return next
}

/** `POST /topology/layouts`. Errors are shown inside the dialog form. */
export function useCreateLayout() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (body: SaveTopologyLayoutRequest) =>
      api.post<TopologyLayout>('/topology/layouts', body),
    meta: { errorToast: false },
    onSuccess: (layout) => {
      queryClient.setQueryData<Items<TopologyLayout>>(topologyKeys.layouts(), (old) => ({
        items: upsertLayout(old?.items, layout),
      }))
      void queryClient.invalidateQueries({ queryKey: topologyKeys.layouts() })
    },
  })
}

interface UpdateVariables {
  id: string
  body: SaveTopologyLayoutRequest
  /** Silent saves (autosave) do not toast their errors. */
  silent?: boolean
}

/**
 * `PUT /topology/layouts/{id}` (full replace). The cached list is updated
 * optimistically so renames and "set default" feel instant; it rolls back
 * on failure.
 */
export function useUpdateLayout() {
  const queryClient = useQueryClient()
  const key = topologyKeys.layouts()
  return useMutation({
    mutationFn: ({ id, body }: UpdateVariables) =>
      api.put<TopologyLayout>(`/topology/layouts/${id}`, body),
    meta: { errorToast: false },
    onMutate: async ({ id, body }) => {
      await queryClient.cancelQueries({ queryKey: key })
      const previous = queryClient.getQueryData<Items<TopologyLayout>>(key)
      const current = previous?.items.find((l) => l.id === id)
      if (previous && current) {
        const optimistic: TopologyLayout = {
          ...current,
          name: body.name,
          is_default: body.is_default ?? current.is_default,
          positions: body.positions,
          viewport: body.viewport,
          options: body.options ?? current.options,
        }
        queryClient.setQueryData<Items<TopologyLayout>>(key, {
          items: upsertLayout(previous.items, optimistic),
        })
      }
      return { previous }
    },
    onError: (_error, _vars, context) => {
      if (context?.previous) queryClient.setQueryData(key, context.previous)
    },
    onSuccess: (layout) => {
      queryClient.setQueryData<Items<TopologyLayout>>(key, (old) => ({
        items: upsertLayout(old?.items, layout),
      }))
    },
    onSettled: (_data, _error, vars) => {
      // Autosave fires often: let the next natural refetch reconcile instead.
      if (!vars.silent) void queryClient.invalidateQueries({ queryKey: key })
    },
  })
}

/** `DELETE /topology/layouts/{id}`. */
export function useDeleteLayout() {
  const queryClient = useQueryClient()
  const key = topologyKeys.layouts()
  return useMutation({
    mutationFn: (id: string) => api.delete<void>(`/topology/layouts/${id}`),
    onSuccess: (_data, id) => {
      queryClient.setQueryData<Items<TopologyLayout>>(key, (old) =>
        old ? { items: old.items.filter((l) => l.id !== id) } : old,
      )
      void queryClient.invalidateQueries({ queryKey: key })
    },
  })
}
