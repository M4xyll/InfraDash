import { useSyncExternalStore } from 'react'

import { realtime } from './client'
import type { ConnectionState } from './types'

/** Live connection state of the realtime socket. */
export function useRealtimeStatus(): ConnectionState {
  return useSyncExternalStore(realtime.subscribeState, realtime.getState, realtime.getState)
}
