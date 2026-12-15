import { useQueryClient } from '@tanstack/react-query'
import { useEffect, useRef } from 'react'

import { queryRoots } from '@/api/queryKeys'
import { useRealtimeEvent } from '@/lib/realtime'

/**
 * Deleting or renaming an asset frees or relabels its addresses, but the
 * `inventory` topic only refreshes asset queries. While an IPAM page is open,
 * refresh the `ipam` root too (debounced: bulk deletes arrive in bursts).
 */
export function useIpamRealtime(): void {
  const queryClient = useQueryClient()
  const timer = useRef<number | null>(null)
  useEffect(
    () => () => {
      if (timer.current !== null) window.clearTimeout(timer.current)
    },
    [],
  )
  useRealtimeEvent(
    'inventory',
    () => {
      if (timer.current !== null) window.clearTimeout(timer.current)
      timer.current = window.setTimeout(() => {
        timer.current = null
        void queryClient.invalidateQueries({ queryKey: queryRoots.ipam })
      }, 800)
    },
    { event: ['asset.deleted', 'asset.updated'] },
  )
}
