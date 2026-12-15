import { useMutation, useQuery, useQueryClient, type QueryClient } from '@tanstack/react-query'

import { api } from '@/api/client'
import { queryKeys } from '@/api/queryKeys'
import type { CreateRoleRequest, Items, Permission, Role, UpdateRoleRequest } from '@/api/types'

import { auditKeys, permissionKeys, roleKeys, userKeys } from './keys'

/** Mutation key of role saves (create and update), for the editor's pending state. */
export const roleSaveMutationKey = [...roleKeys.all, 'save'] as const

/** `GET /roles` [users:read]. */
export function useRoles(enabled = true) {
  return useQuery({
    queryKey: roleKeys.list(),
    queryFn: ({ signal }) => api.get<Items<Role>>('/roles', { signal }),
    select: (data) => data.items,
    enabled,
  })
}

/** `GET /permissions` (any signed-in user): the catalog changes only with the server. */
export function usePermissionCatalog(enabled = true) {
  return useQuery({
    queryKey: permissionKeys.catalog(),
    queryFn: ({ signal }) => api.get<Items<Permission>>('/permissions', { signal }),
    select: (data) => data.items,
    staleTime: 30 * 60_000,
    enabled,
  })
}

/** A role change renames users' role badges and may change the caller's own permissions. */
function invalidateRoleChange(queryClient: QueryClient) {
  void queryClient.invalidateQueries({ queryKey: roleKeys.all })
  void queryClient.invalidateQueries({ queryKey: userKeys.all })
  void queryClient.invalidateQueries({ queryKey: auditKeys.all })
  void queryClient.invalidateQueries({ queryKey: queryKeys.me })
}

/** `POST /roles`. Errors are shown by the editor. */
export function useCreateRole() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationKey: roleSaveMutationKey,
    mutationFn: (body: CreateRoleRequest) => api.post<Role>('/roles', body),
    meta: { errorToast: false },
    onSuccess: () => invalidateRoleChange(queryClient),
  })
}

/** `PATCH /roles/{id}` (system roles: 409). */
export function useUpdateRole() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationKey: roleSaveMutationKey,
    mutationFn: ({ id, body }: { id: string; body: UpdateRoleRequest }) =>
      api.patch<Role>(`/roles/${encodeURIComponent(id)}`, body),
    meta: { errorToast: false },
    onSuccess: () => invalidateRoleChange(queryClient),
  })
}

/** `DELETE /roles/{id}` (system or in use: 409). Optimistically removed from the list. */
export function useDeleteRole() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (id: string) => api.delete<void>(`/roles/${encodeURIComponent(id)}`),
    meta: { errorToast: false },
    onMutate: async (id) => {
      await queryClient.cancelQueries({ queryKey: roleKeys.list() })
      const previous = queryClient.getQueryData<Items<Role>>(roleKeys.list())
      if (previous) {
        queryClient.setQueryData<Items<Role>>(roleKeys.list(), {
          items: previous.items.filter((r) => r.id !== id),
        })
      }
      return { previous }
    },
    onError: (_error, _id, context) => {
      if (context?.previous) queryClient.setQueryData(roleKeys.list(), context.previous)
    },
    onSettled: () => invalidateRoleChange(queryClient),
  })
}
