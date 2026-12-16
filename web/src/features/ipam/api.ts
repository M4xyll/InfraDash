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
  AddressListParams,
  AllocateAddressRequest,
  CreateAddressRequest,
  CreateSubnetRangeRequest,
  CreateSubnetRequest,
  IPAddress,
  IpamSummary,
  Items,
  List,
  Subnet,
  SubnetListParams,
  SubnetRange,
  SubnetSlot,
  UpdateAddressRequest,
  UpdateSubnetRequest,
} from '@/api/types'

import { GRID_PAGE_SIZE, pageOffset } from './lib/gridPaging'

/** Filters of the subnet tree (everything is fetched, then nested client-side). */
export type SubnetFilters = Omit<SubnetListParams, 'limit' | 'offset'>

/**
 * Query keys of the IPAM feature, all under the `ipam` root. Address
 * changes alter subnet usage, so mutations invalidate the whole root.
 */
export const ipamKeys = {
  all: queryRoots.ipam,
  summary: () => [...queryRoots.ipam, 'summary'] as const,
  subnetTree: (filters: SubnetFilters) => [...queryRoots.ipam, 'subnets', 'tree', filters] as const,
  subnet: (id: string) => [...queryRoots.ipam, 'subnets', 'detail', id] as const,
  slots: (id: string, page: number) => [...queryRoots.ipam, 'subnets', 'slots', id, page] as const,
  free: (id: string, limit: number) => [...queryRoots.ipam, 'subnets', 'free', id, limit] as const,
  addresses: () => [...queryRoots.ipam, 'addresses'] as const,
  addressList: (params: AddressListParams) =>
    [...queryRoots.ipam, 'addresses', 'list', params] as const,
}

/** The list endpoint caps `limit` at 500; the tree needs every subnet. */
const SUBNET_PAGE = 500
/** Safety stop for pathological inventories (the tree stays usable well below this). */
const SUBNET_CAP = 10_000

/** Refreshes IPAM and the views that show addresses (asset primary IP, dashboard). */
function invalidateIpam(queryClient: QueryClient, opts: { assets?: boolean } = {}): void {
  void queryClient.invalidateQueries({ queryKey: queryRoots.ipam })
  void queryClient.invalidateQueries({ queryKey: queryRoots.overview })
  if (opts.assets) void queryClient.invalidateQueries({ queryKey: queryRoots.assets })
}

/** `GET /ipam/summary`. */
export function useIpamSummary() {
  return useQuery({
    queryKey: ipamKeys.summary(),
    queryFn: ({ signal }) => api.get<IpamSummary>('/ipam/summary', { signal }),
  })
}

/** Every subnet matching `filters` (pages of 500 fetched in sequence). */
export function useSubnetTreeData(filters: SubnetFilters, options: { enabled?: boolean } = {}) {
  return useQuery({
    queryKey: ipamKeys.subnetTree(filters),
    queryFn: async ({ signal }) => {
      const items: Subnet[] = []
      let total = 0
      do {
        const page = await api.get<List<Subnet>>('/ipam/subnets', {
          params: { ...filters, limit: SUBNET_PAGE, offset: items.length },
          signal,
        })
        items.push(...page.items)
        total = page.total
        if (page.items.length === 0) break
      } while (items.length < total && items.length < SUBNET_CAP)
      return { items, total }
    },
    placeholderData: keepPreviousData,
    enabled: options.enabled ?? true,
  })
}

/** `GET /ipam/subnets/{id}`. */
export function useSubnet(id: string | undefined) {
  return useQuery({
    queryKey: ipamKeys.subnet(id ?? ''),
    queryFn: ({ signal }) => api.get<Subnet>(`/ipam/subnets/${id ?? ''}`, { signal }),
    enabled: Boolean(id),
  })
}

/** One /24 page of `GET /ipam/subnets/{id}/slots` (IPv4 only). */
export function useSubnetSlots(id: string, page: number, options: { enabled?: boolean } = {}) {
  return useQuery({
    queryKey: ipamKeys.slots(id, page),
    queryFn: ({ signal }) =>
      api.get<List<SubnetSlot>>(`/ipam/subnets/${id}/slots`, {
        params: { offset: pageOffset(page), limit: GRID_PAGE_SIZE },
        signal,
      }),
    placeholderData: keepPreviousData,
    enabled: options.enabled ?? true,
  })
}

/** Warms the cache for an adjacent grid page (hover/focus on the pager). */
export function prefetchSubnetSlots(queryClient: QueryClient, id: string, page: number): void {
  void queryClient.prefetchQuery({
    queryKey: ipamKeys.slots(id, page),
    queryFn: ({ signal }) =>
      api.get<List<SubnetSlot>>(`/ipam/subnets/${id}/slots`, {
        params: { offset: pageOffset(page), limit: GRID_PAGE_SIZE },
        signal,
      }),
  })
}

/** `GET /ipam/subnets/{id}/free` (fetched on demand by the copy dialog). */
export function useFreeAddresses(id: string, limit: number, options: { enabled?: boolean } = {}) {
  return useQuery({
    queryKey: ipamKeys.free(id, limit),
    queryFn: ({ signal }) =>
      api.get<Items<string>>(`/ipam/subnets/${id}/free`, { params: { limit }, signal }),
    enabled: options.enabled ?? true,
    staleTime: 0,
  })
}

/** `GET /ipam/addresses`. */
export function useAddressList(params: AddressListParams, options: { enabled?: boolean } = {}) {
  return useQuery({
    queryKey: ipamKeys.addressList(params),
    queryFn: ({ signal }) => api.get<List<IPAddress>>('/ipam/addresses', { params, signal }),
    placeholderData: keepPreviousData,
    enabled: options.enabled ?? true,
  })
}

/** `POST /ipam/subnets`. Errors are shown inside the form. */
export function useCreateSubnet() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (body: CreateSubnetRequest) => api.post<Subnet>('/ipam/subnets', body),
    meta: { errorToast: false },
    onSuccess: () => invalidateIpam(queryClient),
  })
}

/** `PATCH /ipam/subnets/{id}`. Errors are shown inside the form. */
export function useUpdateSubnet() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: ({ id, body }: { id: string; body: UpdateSubnetRequest }) =>
      api.patch<Subnet>(`/ipam/subnets/${id}`, body),
    meta: { errorToast: false },
    onSuccess: (subnet) => {
      queryClient.setQueryData(ipamKeys.subnet(subnet.id), subnet)
      invalidateIpam(queryClient)
    },
  })
}

/** `DELETE /ipam/subnets/{id}` (cascades its addresses). */
export function useDeleteSubnet() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (id: string) => api.delete<void>(`/ipam/subnets/${id}`),
    onSuccess: (_data, id) => {
      queryClient.removeQueries({ queryKey: ipamKeys.subnet(id) })
      invalidateIpam(queryClient, { assets: true })
    },
  })
}

/** `POST /ipam/subnets/{id}/allocate`: next free address. */
export function useAllocateAddress(subnetId: string) {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (body: AllocateAddressRequest) =>
      api.post<IPAddress>(`/ipam/subnets/${subnetId}/allocate`, body),
    meta: { errorToast: false },
    onSuccess: () => invalidateIpam(queryClient, { assets: true }),
  })
}

/** `POST /ipam/subnets/{id}/ranges`. */
export function useCreateSubnetRange(subnetId: string) {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (body: CreateSubnetRangeRequest) =>
      api.post<Items<SubnetRange>>(`/ipam/subnets/${subnetId}/ranges`, body),
    meta: { errorToast: false },
    onSuccess: () => invalidateIpam(queryClient),
  })
}

/** `DELETE /ipam/subnets/{id}/ranges/{rid}`. */
export function useDeleteSubnetRange(subnetId: string) {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (rangeId: string) =>
      api.delete<void>(`/ipam/subnets/${subnetId}/ranges/${rangeId}`),
    meta: { errorToast: false },
    onSuccess: () => invalidateIpam(queryClient),
  })
}

/** `POST /ipam/addresses`. */
export function useCreateAddress() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (body: CreateAddressRequest) => api.post<IPAddress>('/ipam/addresses', body),
    meta: { errorToast: false },
    onSuccess: () => invalidateIpam(queryClient, { assets: true }),
  })
}

/** `PATCH /ipam/addresses/{id}`. */
export function useUpdateAddress() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: ({ id, body }: { id: string; body: UpdateAddressRequest }) =>
      api.patch<IPAddress>(`/ipam/addresses/${id}`, body),
    meta: { errorToast: false },
    onSuccess: () => invalidateIpam(queryClient, { assets: true }),
  })
}

type AddressListSnapshot = [readonly unknown[], List<IPAddress> | undefined][]

/**
 * `DELETE /ipam/addresses/{id}` (release). Optimistic: the row leaves the
 * address lists at once and comes back if the server refuses.
 */
export function useReleaseAddress() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (ip: Pick<IPAddress, 'id'>) => api.delete<void>(`/ipam/addresses/${ip.id}`),
    onMutate: async (ip) => {
      await queryClient.cancelQueries({ queryKey: ipamKeys.addresses() })
      const snapshot: AddressListSnapshot = queryClient.getQueriesData<List<IPAddress>>({
        queryKey: ipamKeys.addresses(),
      })
      queryClient.setQueriesData<List<IPAddress>>({ queryKey: ipamKeys.addresses() }, (old) =>
        old
          ? {
              ...old,
              items: old.items.filter((a) => a.id !== ip.id),
              total: Math.max(0, old.total - 1),
            }
          : old,
      )
      return { snapshot }
    },
    onError: (_error, _ip, context) => {
      context?.snapshot.forEach(([key, data]) => queryClient.setQueryData(key, data))
    },
    onSettled: () => invalidateIpam(queryClient, { assets: true }),
  })
}
