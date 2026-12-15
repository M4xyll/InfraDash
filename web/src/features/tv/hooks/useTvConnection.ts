import { isConnectionError } from '@/api/errors'
import { useRealtimeStatus } from '@/lib/realtime'

/** What the TV tells people about its data source. */
export type TvConnection = 'live' | 'connecting' | 'reconnecting' | 'polling' | 'offline'

/**
 * Combines the realtime socket state with the last overview request: the
 * screen stays useful on polling alone, and says so.
 */
export function useTvConnection(overviewError: unknown): TvConnection {
  const socket = useRealtimeStatus()
  if (isConnectionError(overviewError)) return 'offline'
  if (socket === 'open') return 'live'
  if (socket === 'connecting') return 'connecting'
  if (socket === 'reconnecting') return 'reconnecting'
  return 'polling'
}
