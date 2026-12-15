import type { QueryClient } from '@tanstack/react-query'
import { useEffect } from 'react'

import { queryRoots } from '@/api/queryKeys'
import type { RealtimeTopic } from '@/api/types'

import { realtime } from './client'
import type { TimerApi } from './types'

/** Query-key prefix: every query whose key starts with it is refreshed. */
export type InvalidationKey = readonly string[]

/**
 * Query keys refreshed when a topic emits (architecture.md §7), mostly whole
 * roots. `status` carries `agent.connection_changed`, hence `agents`.
 * `inventory` only refreshes the topology graph (`topologyKeys.graph` in
 * features/topology/api.ts): saved layouts do not change with assets.
 */
export const TOPIC_INVALIDATIONS: Partial<Record<RealtimeTopic, readonly InvalidationKey[]>> = {
  inventory: [queryRoots.assets, [...queryRoots.topology, 'graph']],
  status: [
    queryRoots.assets,
    queryRoots.overview,
    queryRoots.status,
    queryRoots.monitors,
    queryRoots.agents,
  ],
  ddos: [queryRoots.ddos, queryRoots.overview],
}

export interface BatchedInvalidator {
  /** Queues query keys; they are flushed together after the quiet period. */
  add(keys: readonly InvalidationKey[]): void
  /** Flushes immediately (used on teardown). */
  flush(): void
  /** Drops pending keys and timers. */
  cancel(): void
}

/**
 * Trailing debounce of query invalidations: bursts of events (a host reboot
 * produces dozens) collapse into one refetch per key. `maxWaitMs` bounds the
 * delay under a continuous stream so screens never go stale.
 */
export function createBatchedInvalidator(
  invalidate: (key: InvalidationKey) => void,
  options: {
    waitMs?: number
    maxWaitMs?: number
    timers?: Pick<TimerApi, 'setTimeout' | 'clearTimeout'>
    now?: () => number
  } = {},
): BatchedInvalidator {
  const { waitMs = 500, maxWaitMs = 2_000 } = options
  const timers = options.timers ?? {
    setTimeout: (fn: () => void, ms: number) => globalThis.setTimeout(fn, ms),
    clearTimeout: (id: unknown) => globalThis.clearTimeout(id as ReturnType<typeof setTimeout>),
  }
  const now = options.now ?? (() => Date.now())
  // Keyed by the serialised prefix so equal arrays from different events dedupe.
  const pending = new Map<string, InvalidationKey>()
  let timer: unknown = null
  let firstAt = 0

  const flush = () => {
    if (timer !== null) timers.clearTimeout(timer)
    timer = null
    const keys = [...pending.values()]
    pending.clear()
    keys.forEach((key) => invalidate(key))
  }

  return {
    add(keys) {
      if (keys.length === 0) return
      if (pending.size === 0) firstAt = now()
      keys.forEach((key) => pending.set(JSON.stringify(key), key))
      if (timer !== null) timers.clearTimeout(timer)
      const remaining = Math.max(0, maxWaitMs - (now() - firstAt))
      timer = timers.setTimeout(flush, Math.min(waitMs, remaining))
    },
    flush,
    cancel() {
      if (timer !== null) timers.clearTimeout(timer)
      timer = null
      pending.clear()
    },
  }
}

/**
 * Global wiring: keeps the query cache fresh from realtime events. Mounted
 * once by the authenticated app shell (and the TV layout).
 */
export function useRealtimeInvalidation(queryClient: QueryClient): void {
  useEffect(() => {
    const batch = createBatchedInvalidator((key) => {
      void queryClient.invalidateQueries({ queryKey: key })
    })
    const unsubscribers = (Object.keys(TOPIC_INVALIDATIONS) as RealtimeTopic[]).map((topic) =>
      realtime.subscribe(topic, () => batch.add(TOPIC_INVALIDATIONS[topic] ?? [])),
    )
    return () => {
      unsubscribers.forEach((u) => u())
      batch.cancel()
    }
  }, [queryClient])
}
