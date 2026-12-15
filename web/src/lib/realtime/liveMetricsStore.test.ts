import { describe, expect, it, vi } from 'vitest'

import type { LiveMetrics } from '@/api/types'

import { BandwidthTotalStore, LiveMetricsStore } from './liveMetricsStore'

const sample = (asset_id: string, ts: string, cpu_pct = 10): LiveMetrics => ({
  asset_id,
  ts,
  cpu_pct,
  mem_used: null,
  mem_total: null,
  disk_used: null,
  disk_total: null,
  net_rx_bps: null,
  net_tx_bps: null,
  load1: null,
})

describe('LiveMetricsStore', () => {
  it('keeps the newest sample per asset', () => {
    const store = new LiveMetricsStore()
    store.upsert(sample('a', '2026-12-15T12:00:05Z', 50))
    store.upsert(sample('a', '2026-12-15T12:00:00Z', 10))
    expect(store.get('a')?.cpu_pct).toBe(50)
    store.seed([sample('a', '2026-12-15T12:00:10Z', 70), sample('b', '2026-12-15T12:00:10Z')])
    expect(store.get('a')?.cpu_pct).toBe(70)
    expect(store.getAll().size).toBe(2)
  })

  it('returns a stable snapshot until something changes', () => {
    const store = new LiveMetricsStore()
    store.upsert(sample('a', '2026-12-15T12:00:00Z'))
    const first = store.getAll()
    expect(store.getAll()).toBe(first)
    store.upsert(sample('a', '2026-12-15T12:00:05Z'))
    expect(store.getAll()).not.toBe(first)
  })

  it('coalesces notifications into one microtask', async () => {
    const store = new LiveMetricsStore()
    const listener = vi.fn()
    store.subscribe(listener)
    store.upsert(sample('a', '2026-12-15T12:00:00Z'))
    store.upsert(sample('b', '2026-12-15T12:00:00Z'))
    expect(listener).not.toHaveBeenCalled()
    await Promise.resolve()
    expect(listener).toHaveBeenCalledTimes(1)
  })

  it('clears on sign-out', () => {
    const store = new LiveMetricsStore()
    store.upsert(sample('a', '2026-12-15T12:00:00Z'))
    store.clear()
    expect(store.get('a')).toBeUndefined()
    expect(store.getAll().size).toBe(0)
  })
})

describe('BandwidthTotalStore', () => {
  it('ignores out-of-order values', () => {
    const store = new BandwidthTotalStore()
    const listener = vi.fn()
    store.subscribe(listener)
    store.set({
      ts: '2026-12-15T12:00:05Z',
      rx_bps: 2,
      tx_bps: 1,
      capacity_mbps: 1000,
      usage_pct: 1,
    })
    store.set({
      ts: '2026-12-15T12:00:00Z',
      rx_bps: 9,
      tx_bps: 9,
      capacity_mbps: 1000,
      usage_pct: 9,
    })
    expect(store.get()?.rx_bps).toBe(2)
    expect(listener).toHaveBeenCalledTimes(1)
  })
})
