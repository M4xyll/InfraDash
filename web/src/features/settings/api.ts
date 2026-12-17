import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'

import { api } from '@/api/client'
import { queryKeys, queryRoots } from '@/api/queryKeys'
import type { Settings, SettingsPatch } from '@/api/types'

/** Query keys of the settings feature (`['settings', ...]`; `['settings','public']` is the foundation's). */
export const settingsKeys = {
  all: queryRoots.settings,
  full: () => [...queryRoots.settings, 'all'] as const,
}

/** `GET /settings` [settings:read]. */
export function useSettings() {
  return useQuery({
    queryKey: settingsKeys.full(),
    queryFn: ({ signal }) => api.get<Settings>('/settings', { signal }),
  })
}

/**
 * `PATCH /settings` [settings:write]. The response is the full settings
 * object; the public subset (instance name, thresholds, modules) and Me
 * (2FA enforcement) are refreshed too. Switching a module changes what many
 * endpoints return (integration types, topology, search…): everything is
 * refetched then.
 */
export function useUpdateSettings() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (patch: SettingsPatch) => api.patch<Settings>('/settings', patch),
    meta: { errorToast: false },
    onSuccess: (settings, patch) => {
      queryClient.setQueryData(settingsKeys.full(), settings)
      void queryClient.invalidateQueries({ queryKey: queryKeys.publicSettings })
      if ('security.require_2fa' in patch) {
        void queryClient.invalidateQueries({ queryKey: queryKeys.me })
      }
      if (Object.keys(patch).some((key) => key.startsWith('features.'))) {
        void queryClient.invalidateQueries({
          predicate: (query) => query.queryKey[0] !== settingsKeys.full()[0],
        })
      }
    },
  })
}
