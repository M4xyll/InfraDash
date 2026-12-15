import { useMutation, useQuery, useQueryClient, type QueryClient } from '@tanstack/react-query'

import { api } from '@/api/client'
import { queryKeys, queryRoots } from '@/api/queryKeys'
import { rememberMe } from '@/features/auth/api'
import type {
  Items,
  Me,
  Session,
  TwoFactorDisableRequest,
  TwoFactorEnableRequest,
  TwoFactorEnableResponse,
  TwoFactorSetupResponse,
  UpdateMeRequest,
} from '@/api/types'

/** Query keys of the profile feature. */
export const profileKeys = {
  sessions: () => [...queryRoots.sessions, 'list'] as const,
}

/** Mutation keys, for pending states shown outside the form (dialog footers). */
export const profileMutationKeys = {
  enableTwoFactor: ['me', 'twoFactor', 'enable'] as const,
  disableTwoFactor: ['me', 'twoFactor', 'disable'] as const,
}

function deleteSession(id: string) {
  return api.delete<void>(`/auth/sessions/${encodeURIComponent(id)}`)
}

/** Drops `ids` from the cached session list; returns the previous list for rollback. */
async function removeSessionsFromCache(queryClient: QueryClient, ids: readonly string[]) {
  await queryClient.cancelQueries({ queryKey: profileKeys.sessions() })
  const previous = queryClient.getQueryData<Items<Session>>(profileKeys.sessions())
  if (previous) {
    queryClient.setQueryData<Items<Session>>(profileKeys.sessions(), {
      items: previous.items.filter((s) => !ids.includes(s.id)),
    })
  }
  return { previous }
}

/** `GET /auth/sessions`: the caller's live sessions (current first). */
export function useSessions(enabled = true) {
  return useQuery({
    queryKey: profileKeys.sessions(),
    queryFn: ({ signal }) => api.get<Items<Session>>('/auth/sessions', { signal }),
    select: (data) =>
      data.items
        .slice()
        .sort(
          (a, b) =>
            Number(b.current) - Number(a.current) || b.last_seen_at.localeCompare(a.last_seen_at),
        ),
    enabled,
  })
}

/** `DELETE /auth/sessions/{id}`; the session disappears from the list immediately. */
export function useRevokeSession() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: deleteSession,
    meta: { errorToast: false },
    onMutate: (id) => removeSessionsFromCache(queryClient, [id]),
    onError: (_error, _id, context) => {
      if (context?.previous) queryClient.setQueryData(profileKeys.sessions(), context.previous)
    },
    onSettled: () => queryClient.invalidateQueries({ queryKey: queryRoots.sessions }),
  })
}

/**
 * Signs out several sessions (there is no bulk endpoint). Every request is
 * attempted; the first failure is rethrown once all of them have settled,
 * and the refetch shows which sessions are still alive.
 */
export function useRevokeSessions() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: async (ids: readonly string[]) => {
      const results = await Promise.allSettled(ids.map(deleteSession))
      const failure = results.find((r): r is PromiseRejectedResult => r.status === 'rejected')
      if (failure) throw failure.reason
    },
    meta: { errorToast: false },
    onMutate: (ids) => removeSessionsFromCache(queryClient, ids),
    onSettled: () => queryClient.invalidateQueries({ queryKey: queryRoots.sessions }),
  })
}

/** `POST /auth/2fa/setup`: a pending secret (409 when 2FA is already on). */
export function useTwoFactorSetup() {
  return useMutation({
    mutationFn: () => api.post<TwoFactorSetupResponse>('/auth/2fa/setup'),
    meta: { errorToast: false },
  })
}

/** `POST /auth/2fa/enable`: returns the recovery codes, shown once. */
export function useEnableTwoFactor() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationKey: profileMutationKeys.enableTwoFactor,
    mutationFn: (body: TwoFactorEnableRequest) =>
      api.post<TwoFactorEnableResponse>('/auth/2fa/enable', body),
    meta: { errorToast: false },
    // Refresh Me right away: it clears must_setup_2fa and unlocks the app.
    onSuccess: () => queryClient.invalidateQueries({ queryKey: queryKeys.me }),
  })
}

/** `POST /auth/2fa/disable` (password + current code). */
export function useDisableTwoFactor() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationKey: profileMutationKeys.disableTwoFactor,
    mutationFn: (body: TwoFactorDisableRequest) => api.post<void>('/auth/2fa/disable', body),
    meta: { errorToast: false },
    onSuccess: () => queryClient.invalidateQueries({ queryKey: queryKeys.me }),
  })
}

/** `PATCH /auth/me` (display name, language). Errors are shown by the caller. */
export function useUpdateProfile() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (body: UpdateMeRequest) => api.patch<Me>('/auth/me', body),
    meta: { errorToast: false },
    onSuccess: (me) => rememberMe(queryClient, me),
  })
}
