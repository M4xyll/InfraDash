import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'

import { api } from '@/api/client'
import { queryRoots } from '@/api/queryKeys'
import type {
  CreateNotificationChannelRequest,
  Items,
  NotificationChannel,
  OkMessage,
  UpdateNotificationChannelRequest,
} from '@/api/types'

/** Query keys of notification channels (root `notifications`). */
export const channelKeys = {
  all: queryRoots.notifications,
  list: () => [...queryRoots.notifications, 'channels'] as const,
}

type ChannelItems = Items<NotificationChannel>

/** `GET /notifications/channels`. */
export function useChannels() {
  return useQuery({
    queryKey: channelKeys.list(),
    queryFn: ({ signal }) => api.get<ChannelItems>('/notifications/channels', { signal }),
    select: (data) => data.items,
  })
}

/** `POST /notifications/channels` (422 shown in the form). */
export function useCreateChannel() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (body: CreateNotificationChannelRequest) =>
      api.post<NotificationChannel>('/notifications/channels', body),
    meta: { errorToast: false },
    onSuccess: (created) => {
      queryClient.setQueryData<ChannelItems>(channelKeys.list(), (data) =>
        data ? { items: [...data.items, created] } : data,
      )
      void queryClient.invalidateQueries({ queryKey: channelKeys.all })
    },
  })
}

/** `PATCH /notifications/channels/{id}` from the edit form. */
export function useUpdateChannel() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: ({ id, body }: { id: string; body: UpdateNotificationChannelRequest }) =>
      api.patch<NotificationChannel>(`/notifications/channels/${id}`, body),
    meta: { errorToast: false },
    onSuccess: () => void queryClient.invalidateQueries({ queryKey: channelKeys.all }),
  })
}

/** Enabled switch of the table: optimistic with rollback. */
export function useToggleChannel() {
  const queryClient = useQueryClient()
  const key = channelKeys.list()
  return useMutation({
    mutationFn: ({ id, enabled }: { id: string; enabled: boolean }) =>
      api.patch<NotificationChannel>(`/notifications/channels/${id}`, { enabled }),
    onMutate: async ({ id, enabled }) => {
      await queryClient.cancelQueries({ queryKey: key })
      const previous = queryClient.getQueryData<ChannelItems>(key)
      queryClient.setQueryData<ChannelItems>(key, (data) =>
        data ? { items: data.items.map((c) => (c.id === id ? { ...c, enabled } : c)) } : data,
      )
      return { previous }
    },
    onError: (_error, _vars, context) => {
      if (context?.previous) queryClient.setQueryData(key, context.previous)
    },
    onSettled: () => void queryClient.invalidateQueries({ queryKey: channelKeys.all }),
  })
}

/** `DELETE /notifications/channels/{id}`. */
export function useDeleteChannel() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (id: string) => api.delete<void>(`/notifications/channels/${id}`),
    onSuccess: () => void queryClient.invalidateQueries({ queryKey: channelKeys.all }),
  })
}

/**
 * `POST /notifications/channels/{id}/test`: sends a test message with the
 * saved settings. A failed delivery is `{ ok: false }`, not an error.
 */
export function useTestChannel() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (id: string) => api.post<OkMessage>(`/notifications/channels/${id}/test`),
    meta: { errorToast: false },
    // last_sent_at / last_error change after a test.
    onSettled: () => void queryClient.invalidateQueries({ queryKey: channelKeys.all }),
  })
}
