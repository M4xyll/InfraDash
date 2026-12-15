import {
  keepPreviousData,
  useMutation,
  useQuery,
  useQueryClient,
  type QueryClient,
} from '@tanstack/react-query'

import { api } from '@/api/client'
import { queryKeys } from '@/api/queryKeys'
import type {
  CreateUserRequest,
  List,
  ResetPasswordRequest,
  UpdateUserRequest,
  User,
  UserListParams,
} from '@/api/types'

import { auditKeys, roleKeys, tokenKeys, userKeys } from './keys'

/** Mutation keys, for pending indicators outside the form (sheet footers). */
export const userMutationKeys = {
  create: [...userKeys.all, 'create'] as const,
  update: [...userKeys.all, 'update'] as const,
}

/** Server page-size cap: the directory loads every account in one call. */
const DIRECTORY_LIMIT = 500

/** `GET /users` (paginated, filtered). */
export function useUsers(params: UserListParams) {
  return useQuery({
    queryKey: userKeys.list(params),
    queryFn: ({ signal }) => api.get<List<User>>('/users', { params, signal }),
    placeholderData: keepPreviousData,
  })
}

/** Every user (up to 500), for owner pickers. */
export function useUserDirectory(enabled = true) {
  return useQuery({
    queryKey: userKeys.directory(),
    queryFn: ({ signal }) =>
      api.get<List<User>>('/users', {
        params: { limit: DIRECTORY_LIMIT, sort: 'username' },
        signal,
      }),
    enabled,
    staleTime: 60_000,
  })
}

/**
 * Refreshes what a user change can affect: the users lists, role user
 * counts, the audit log and, when the caller changed their own account, Me.
 */
function invalidateUserChange(queryClient: QueryClient) {
  void queryClient.invalidateQueries({ queryKey: userKeys.all })
  void queryClient.invalidateQueries({ queryKey: roleKeys.all })
  void queryClient.invalidateQueries({ queryKey: auditKeys.all })
  void queryClient.invalidateQueries({ queryKey: queryKeys.me })
}

/** `POST /users`. Errors are shown by the form (guards, 422). */
export function useCreateUser() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationKey: userMutationKeys.create,
    mutationFn: (body: CreateUserRequest) => api.post<User>('/users', body),
    meta: { errorToast: false },
    onSuccess: () => invalidateUserChange(queryClient),
  })
}

/** `PATCH /users/{id}`. Errors are surfaced by the caller (guards). */
export function useUpdateUser() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationKey: userMutationKeys.update,
    mutationFn: ({ id, body }: { id: string; body: UpdateUserRequest }) =>
      api.patch<User>(`/users/${encodeURIComponent(id)}`, body),
    meta: { errorToast: false },
    onSuccess: () => invalidateUserChange(queryClient),
  })
}

/** `POST /users/{id}/reset-password` (revokes the user's sessions). */
export function useResetUserPassword() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: ({ id, body }: { id: string; body: ResetPasswordRequest }) =>
      api.post<void>(`/users/${encodeURIComponent(id)}/reset-password`, body),
    meta: { errorToast: false },
    onSuccess: () => invalidateUserChange(queryClient),
  })
}

/** `POST /users/{id}/reset-2fa` (lost authenticator). */
export function useResetUserTwoFactor() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (id: string) => api.post<void>(`/users/${encodeURIComponent(id)}/reset-2fa`),
    meta: { errorToast: false },
    onSuccess: () => invalidateUserChange(queryClient),
  })
}

/** `DELETE /users/{id}` (sessions and tokens cascade). */
export function useDeleteUser() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (id: string) => api.delete<void>(`/users/${encodeURIComponent(id)}`),
    meta: { errorToast: false },
    onSuccess: () => {
      invalidateUserChange(queryClient)
      void queryClient.invalidateQueries({ queryKey: tokenKeys.all })
    },
  })
}
