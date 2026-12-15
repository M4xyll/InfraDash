/**
 * Realtime public API. Features import from '@/lib/realtime':
 *   useRealtimeEvent, useRealtimeTypedEvent, useRealtimeStatus,
 *   useLiveMetrics, useBandwidthTotal
 */
export { realtime, buildSocketUrl } from './client'
export { RealtimeManager } from './manager'
export type { ConnectionState, RealtimeHandler, RealtimeSocket } from './types'
export {
  useRealtimeEvent,
  useRealtimeTypedEvent,
  type RealtimeEventOptions,
} from './useRealtimeEvent'
export { useRealtimeStatus } from './useRealtimeStatus'
export { useLiveMetrics } from './useLiveMetrics'
export { useBandwidthTotal } from './useBandwidthTotal'
export { liveMetricsStore, bandwidthTotalStore } from './liveMetricsStore'
export {
  useRealtimeInvalidation,
  createBatchedInvalidator,
  TOPIC_INVALIDATIONS,
} from './invalidation'
