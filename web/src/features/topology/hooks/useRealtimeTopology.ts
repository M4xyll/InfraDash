import { useRealtimeTypedEvent } from '@/lib/realtime'

import { nodeIdForAsset } from '../lib/model'
import type { TopologyStore } from '../state/topologyStore'

/**
 * Applies status and agent events to the canvas without a refetch or a
 * relayout: only the affected node is re-rendered. Inventory events are
 * handled by the foundation (they invalidate the `topology` root, and the
 * refetched graph merges in with positions kept).
 */
export function useRealtimeTopology(store: TopologyStore): void {
  useRealtimeTypedEvent('asset.status_changed', 'status', (data, message) => {
    store.setStatus(nodeIdForAsset(data.kind, data.asset_id), data.to, eventTime(message.at))
  })
  useRealtimeTypedEvent('agent.connection_changed', 'status', (data, message) => {
    store.setAgent(data.asset_id, data.online, eventTime(message.at))
  })
}

function eventTime(at: string): number {
  const ms = Date.parse(at)
  return Number.isFinite(ms) ? ms : Date.now()
}
