import { describe, expect, it } from 'vitest'

import type { BandwidthTotal } from '@/api/types'

import { BandwidthTotalStore } from './liveMetricsStore'
import { clearTotalWhenDisconnected } from './metricsFeed'
import type { ConnectionState } from './types'

const total = (ts: string, rx_bps: number): BandwidthTotal => ({
  ts,
  rx_bps,
  tx_bps: 1,
  capacity_mbps: 1000,
  usage_pct: 1,
})

/** Connection double: state changes are pushed with `go`. */
function fakeConnection(initial: ConnectionState) {
  let state = initial
  const listeners = new Set<() => void>()
  return {
    getState: () => state,
    subscribeState: (listener: () => void) => {
      listeners.add(listener)
      return () => {
        listeners.delete(listener)
      }
    },
    go(next: ConnectionState) {
      state = next
      listeners.forEach((l) => l())
    },
  }
}

describe('clearTotalWhenDisconnected', () => {
  it('drops the fleet total once the socket is no longer open', () => {
    const connection = fakeConnection('open')
    const store = new BandwidthTotalStore()
    clearTotalWhenDisconnected(connection, store)
    store.set(total('2026-12-15T12:00:00Z', 5))
    connection.go('reconnecting')
    expect(store.get()).toBeNull()
  })

  it('keeps values received after reconnecting', () => {
    const connection = fakeConnection('reconnecting')
    const store = new BandwidthTotalStore()
    clearTotalWhenDisconnected(connection, store)
    connection.go('open')
    store.set(total('2026-12-15T12:00:05Z', 7))
    expect(store.get()?.rx_bps).toBe(7)
  })

  it('stops listening when released', () => {
    const connection = fakeConnection('open')
    const store = new BandwidthTotalStore()
    const release = clearTotalWhenDisconnected(connection, store)
    store.set(total('2026-12-15T12:00:00Z', 5))
    release()
    connection.go('idle')
    expect(store.get()?.rx_bps).toBe(5)
  })
})
