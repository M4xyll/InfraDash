import { describe, expect, it } from 'vitest'

import type { BandwidthAsset, BandwidthStats, LiveMetrics } from '@/api/types'

import {
  directionPct,
  p95Reference,
  peakOf,
  showCapacityLine,
  usagePct,
  withLiveRates,
} from './rates'

const asset = (id: string, rx: number, tx: number, capacity: number | null): BandwidthAsset => ({
  asset: { id, kind: 'server', name: id, status: 'up' },
  parent_id: null,
  location_id: null,
  rx_bps: rx,
  tx_bps: tx,
  capacity_mbps: capacity,
  usage_pct: usagePct(rx, tx, capacity),
})

const live = (id: string, ts: string, rx: number | null, tx: number | null): LiveMetrics => ({
  asset_id: id,
  ts,
  cpu_pct: null,
  mem_used: null,
  mem_total: null,
  disk_used: null,
  disk_total: null,
  net_rx_bps: rx,
  net_tx_bps: tx,
  load1: null,
})

const stats = (rx_p95: number, tx_p95: number): BandwidthStats => ({
  rx_avg: 0,
  tx_avg: 0,
  rx_max: 0,
  tx_max: 0,
  rx_p95,
  tx_p95,
  rx_bytes: 0,
  tx_bytes: 0,
})

describe('usage', () => {
  it('uses the busiest direction against the capacity', () => {
    expect(usagePct(200e6, 500e6, 1000)).toBe(50)
    expect(usagePct(1, 1, null)).toBeNull()
    expect(usagePct(1, 1, 0)).toBeNull()
    expect(directionPct(250e6, 1000)).toBe(25)
    expect(directionPct(null, 1000)).toBeNull()
  })
})

describe('withLiveRates', () => {
  const summaryTs = '2026-12-15T12:00:00Z'
  it('applies samples newer than the summary and recomputes usage', () => {
    const map = new Map([
      ['a', live('a', '2026-12-15T12:00:05Z', 800e6, 100e6)],
      ['b', live('b', '2026-12-15T11:59:00Z', 1, 1)],
      ['c', live('c', '2026-12-15T12:00:05Z', null, 5)],
    ])
    const rows = withLiveRates(
      [asset('a', 1, 1, 1000), asset('b', 10, 20, 1000), asset('c', 30, 40, null)],
      map,
      summaryTs,
    )
    expect(rows[0]).toMatchObject({ rx_bps: 800e6, tx_bps: 100e6, usage_pct: 80, live: true })
    expect(rows[1]).toMatchObject({ rx_bps: 10, tx_bps: 20, live: false })
    expect(rows[2]).toMatchObject({ rx_bps: 30, live: false })
  })
})

describe('chart helpers', () => {
  it('picks the busier p95 direction', () => {
    expect(p95Reference(stats(10, 20))).toEqual({ bps: 20, direction: 'tx' })
    expect(p95Reference(stats(30, 20))).toEqual({ bps: 30, direction: 'rx' })
    expect(p95Reference(stats(0, 0))).toBeNull()
    expect(p95Reference(undefined)).toBeNull()
  })

  it('shows the capacity line only when traffic gets close', () => {
    expect(showCapacityLine(300e6, 1000)).toBe(true)
    expect(showCapacityLine(100e6, 1000)).toBe(false)
    expect(showCapacityLine(100e6, null)).toBe(false)
  })

  it('finds the peak of both directions', () => {
    expect(
      peakOf([
        { rx_bps: 1, tx_bps: 9 },
        { rx_bps: 5, tx_bps: 2 },
      ]),
    ).toBe(9)
    expect(peakOf([])).toBe(0)
  })
})
