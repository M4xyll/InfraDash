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
  AllocationListParams,
  CreateAllocationRequest,
  CreatePoolRequest,
  List,
  PoolListParams,
  StorageAllocation,
  StoragePool,
  StorageSummary,
  UpdateAllocationRequest,
  UpdatePoolRequest,
} from '@/api/types'

/** Query keys of the storage feature, all under the `storage` root. */
export const storageKeys = {
  all: queryRoots.storage,
  summary: () => [...queryRoots.storage, 'summary'] as const,
  pools: () => [...queryRoots.storage, 'pools'] as const,
  poolList: (params: PoolListParams) => [...queryRoots.storage, 'pools', 'list', params] as const,
  pool: (id: string) => [...queryRoots.storage, 'pools', 'detail', id] as const,
  allocations: () => [...queryRoots.storage, 'allocations'] as const,
  allocationList: (params: AllocationListParams) =>
    [...queryRoots.storage, 'allocations', 'list', params] as const,
}

/**
 * Pool totals feed the summary, the pool rows and the dashboard; an
 * allocation changes its pool's allocated/overcommit figures. Refresh the
 * whole root (cheap: a handful of queries) plus the overview.
 */
function invalidateStorage(queryClient: QueryClient): void {
  void queryClient.invalidateQueries({ queryKey: queryRoots.storage })
  void queryClient.invalidateQueries({ queryKey: queryRoots.overview })
}

/** `GET /storage/summary`. */
export function useStorageSummary() {
  return useQuery({
    queryKey: storageKeys.summary(),
    queryFn: ({ signal }) => api.get<StorageSummary>('/storage/summary', { signal }),
  })
}

/** `GET /storage/pools`. */
export function usePoolList(params: PoolListParams) {
  return useQuery({
    queryKey: storageKeys.poolList(params),
    queryFn: ({ signal }) => api.get<List<StoragePool>>('/storage/pools', { params, signal }),
    placeholderData: keepPreviousData,
  })
}

/** `GET /storage/pools/{id}`. */
export function usePool(id: string | undefined) {
  return useQuery({
    queryKey: storageKeys.pool(id ?? ''),
    queryFn: ({ signal }) => api.get<StoragePool>(`/storage/pools/${id ?? ''}`, { signal }),
    enabled: Boolean(id),
  })
}

/** `GET /storage/allocations`. */
export function useAllocationList(
  params: AllocationListParams,
  options: { enabled?: boolean } = {},
) {
  return useQuery({
    queryKey: storageKeys.allocationList(params),
    queryFn: ({ signal }) =>
      api.get<List<StorageAllocation>>('/storage/allocations', { params, signal }),
    placeholderData: keepPreviousData,
    enabled: options.enabled ?? true,
  })
}

/** `POST /storage/pools`. Errors are shown inside the form. */
export function useCreatePool() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (body: CreatePoolRequest) => api.post<StoragePool>('/storage/pools', body),
    meta: { errorToast: false },
    onSuccess: () => invalidateStorage(queryClient),
  })
}

/** `PATCH /storage/pools/{id}`. Errors are shown inside the form. */
export function useUpdatePool() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: ({ id, body }: { id: string; body: UpdatePoolRequest }) =>
      api.patch<StoragePool>(`/storage/pools/${id}`, body),
    meta: { errorToast: false },
    onSuccess: (pool) => {
      queryClient.setQueryData(storageKeys.pool(pool.id), pool)
      invalidateStorage(queryClient)
    },
  })
}

/** `DELETE /storage/pools/{id}`. */
export function useDeletePool() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (id: string) => api.delete<void>(`/storage/pools/${id}`),
    onSuccess: (_data, id) => {
      queryClient.removeQueries({ queryKey: storageKeys.pool(id) })
      invalidateStorage(queryClient)
    },
  })
}

/** `POST /storage/allocations`. Errors are shown inside the form. */
export function useCreateAllocation() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (body: CreateAllocationRequest) =>
      api.post<StorageAllocation>('/storage/allocations', body),
    meta: { errorToast: false },
    onSuccess: () => invalidateStorage(queryClient),
  })
}

/** `PATCH /storage/allocations/{id}` (manual allocations only). */
export function useUpdateAllocation() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: ({ id, body }: { id: string; body: UpdateAllocationRequest }) =>
      api.patch<StorageAllocation>(`/storage/allocations/${id}`, body),
    meta: { errorToast: false },
    onSuccess: () => invalidateStorage(queryClient),
  })
}

type AllocationSnapshot = [readonly unknown[], List<StorageAllocation> | undefined][]

/** `DELETE /storage/allocations/{id}`: optimistic removal from the lists. */
export function useDeleteAllocation() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (id: string) => api.delete<void>(`/storage/allocations/${id}`),
    onMutate: async (id) => {
      await queryClient.cancelQueries({ queryKey: storageKeys.allocations() })
      const snapshot: AllocationSnapshot = queryClient.getQueriesData<List<StorageAllocation>>({
        queryKey: storageKeys.allocations(),
      })
      queryClient.setQueriesData<List<StorageAllocation>>(
        { queryKey: storageKeys.allocations() },
        (old) =>
          old
            ? {
                ...old,
                items: old.items.filter((a) => a.id !== id),
                total: Math.max(0, old.total - 1),
              }
            : old,
      )
      return { snapshot }
    },
    onError: (_error, _id, context) => {
      context?.snapshot.forEach(([key, data]) => queryClient.setQueryData(key, data))
    },
    onSettled: () => invalidateStorage(queryClient),
  })
}
