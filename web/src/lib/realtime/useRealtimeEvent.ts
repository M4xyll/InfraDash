import { useEffect, useEffectEvent } from 'react'

import type {
  RealtimeEventMap,
  RealtimeEventName,
  RealtimeMessage,
  RealtimeTopic,
} from '@/api/types'

import { realtime } from './client'

export interface RealtimeEventOptions {
  /** Only deliver these event names (default: every event of the topic). */
  event?: RealtimeEventName | readonly RealtimeEventName[]
  /** Subscribe only while true (default true). */
  enabled?: boolean
}

/**
 * Calls `handler` for every realtime message of `topic` while mounted.
 * The handler may change between renders without resubscribing.
 *
 *   useRealtimeEvent('status', (msg) => { ... }, { event: 'asset.status_changed' })
 */
export function useRealtimeEvent(
  topic: RealtimeTopic,
  handler: (message: RealtimeMessage) => void,
  options: RealtimeEventOptions = {},
): void {
  const { event, enabled = true } = options
  const filterKey = event === undefined ? '' : typeof event === 'string' ? event : event.join(',')
  const onMessage = useEffectEvent((message: RealtimeMessage) => handler(message))

  useEffect(() => {
    if (!enabled) return
    const allowed = filterKey ? new Set(filterKey.split(',')) : null
    return realtime.subscribe(topic, (message) => {
      if (allowed && !allowed.has(message.event)) return
      onMessage(message)
    })
  }, [topic, filterKey, enabled])
}

/**
 * Typed variant for a single event name:
 *   useRealtimeTypedEvent('asset.status_changed', (data) => data.to)
 */
export function useRealtimeTypedEvent<E extends RealtimeEventName>(
  event: E,
  topic: RealtimeTopic,
  handler: (data: RealtimeEventMap[E], message: RealtimeMessage<RealtimeEventMap[E]>) => void,
  options: Omit<RealtimeEventOptions, 'event'> = {},
): void {
  useRealtimeEvent(
    topic,
    (message) =>
      handler(message.data as RealtimeEventMap[E], message as RealtimeMessage<RealtimeEventMap[E]>),
    { ...options, event },
  )
}
