import { api } from '@/api/client'
import { isApiError } from '@/api/errors'
import type { RealtimeTicket } from '@/api/types'

import { RealtimeManager } from './manager'

/** ws(s)://<host>/api/v1/realtime/ws?ticket=… following the page protocol. */
export function buildSocketUrl(
  ticket: string,
  location: Pick<Location, 'protocol' | 'host'> = window.location,
): string {
  const scheme = location.protocol === 'https:' ? 'wss' : 'ws'
  return `${scheme}://${location.host}/api/v1/realtime/ws?ticket=${encodeURIComponent(ticket)}`
}

/**
 * The application-wide realtime connection. Lifecycle is driven by
 * app/RealtimeLifecycle (start when authenticated, stop on sign-out, restart
 * when the auth mode changes). Features use the hooks, not this object.
 */
export const realtime = new RealtimeManager({
  fetchTicket: async () => (await api.post<RealtimeTicket>('/realtime/ticket')).ticket,
  createSocket: (url) => new WebSocket(url),
  socketUrl: (ticket) => buildSocketUrl(ticket),
  isUnauthorized: (error) => isApiError(error) && (error.status === 401 || error.status === 403),
})
