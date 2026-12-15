import {
  queryOptions,
  useMutation,
  useQuery,
  useQueryClient,
  type QueryClient,
} from '@tanstack/react-query'

import { api } from '@/api/client'
import { queryKeys } from '@/api/queryKeys'
import { shouldRetry } from '@/api/queryClient'
import { setCsrfToken } from '@/api/session'
import type {
  ChangePasswordRequest,
  LoginRequest,
  LoginResponse,
  Me,
  SetupRequest,
  SetupStatus,
  TwoFactorVerifyRequest,
  UpdateMeRequest,
} from '@/api/types'

/** Stores a fresh Me: CSRF token for the client + query cache. */
export function rememberMe(queryClient: QueryClient, me: Me): void {
  setCsrfToken(me.csrf_token)
  queryClient.setQueryData(queryKeys.me, me)
}

/** `GET /auth/me`. 401 → not signed in; 401 `mfa_required` → 2FA pending. */
export const meQueryOptions = queryOptions({
  queryKey: queryKeys.me,
  queryFn: async ({ signal }) => {
    const me = await api.get<Me>('/auth/me', { signal })
    setCsrfToken(me.csrf_token)
    return me
  },
  staleTime: 60_000,
  retry: shouldRetry,
})

/** The current user (Me). Errors are handled by the AuthGuard. */
export function useMe() {
  return useQuery(meQueryOptions)
}

/** `GET /setup/status` (public). */
export const setupStatusQueryOptions = queryOptions({
  queryKey: queryKeys.setupStatus,
  queryFn: ({ signal }) => api.get<SetupStatus>('/setup/status', { signal }),
  staleTime: 30_000,
  retry: 1,
})

export function useSetupStatus(options: { enabled?: boolean } = {}) {
  return useQuery({ ...setupStatusQueryOptions, enabled: options.enabled ?? true })
}

/** `POST /auth/login`. On success without MFA, Me is cached. */
export function useLogin() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (body: LoginRequest) => api.post<LoginResponse>('/auth/login', body),
    meta: { errorToast: false },
    onSuccess: (result) => {
      if (!result.mfa_required) rememberMe(queryClient, result.me)
      else queryClient.removeQueries({ queryKey: queryKeys.me })
    },
  })
}

/** `POST /auth/2fa/verify` (TOTP or recovery code). */
export function useVerifyTwoFactor() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (body: TwoFactorVerifyRequest) => api.post<Me>('/auth/2fa/verify', body),
    meta: { errorToast: false },
    onSuccess: (me) => rememberMe(queryClient, me),
  })
}

/** `POST /setup`: creates the first admin and signs in. */
export function useSetup() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (body: SetupRequest) => api.post<Me>('/setup', body),
    meta: { errorToast: false },
    onSuccess: (me) => {
      rememberMe(queryClient, me)
      queryClient.setQueryData<SetupStatus>(queryKeys.setupStatus, (old) =>
        old ? { ...old, needs_setup: false } : old,
      )
    },
  })
}

/** `POST /auth/logout`, then forgets every cached query. */
export function useLogout() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: () => api.post<void>('/auth/logout'),
    meta: { errorToast: false },
    onSettled: () => {
      setCsrfToken(null)
      queryClient.clear()
    },
  })
}

/** `PATCH /auth/me` (display name, locale). */
export function useUpdateMe() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (body: UpdateMeRequest) => api.patch<Me>('/auth/me', body),
    onSuccess: (me) => rememberMe(queryClient, me),
  })
}

/** `POST /auth/password`; refreshes Me (clears must_change_password). */
export function useChangePassword() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (body: ChangePasswordRequest) => api.post<void>('/auth/password', body),
    meta: { errorToast: false },
    onSuccess: () => queryClient.invalidateQueries({ queryKey: queryKeys.me }),
  })
}
