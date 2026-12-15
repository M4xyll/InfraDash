import { describe, expect, it } from 'vitest'

import type { Overview } from '@/api/types'

import {
  freshestBandwidth,
  nowToPoint,
  overviewBandwidth,
  type BandwidthNow,
} from './liveBandwidth'

const reading = (ts: string, rx = 1, tx = 2): BandwidthNow => ({
  ts,
  rx_bps: rx,
  tx_bps: tx,
  capacity_mbps: 1000,
  usage_pct: 0,
})

describe('overviewBandwidth', () => {
  it('stamps the snapshot with generated_at', () => {
    const overview = {
      generated_at: '2026-12-15T10:00:00Z',
      bandwidth: { rx_bps: 5, tx_bps: 7, capacity_mbps: 100, usage_pct: 0.1, top: [] },
    } satisfies Pick<Overview, 'generated_at' | 'bandwidth'>
    expect(overviewBandwidth(overview)).toEqual({
      ts: '2026-12-15T10:00:00Z',
      rx_bps: 5,
      tx_bps: 7,
      capacity_mbps: 100,
      usage_pct: 0.1,
    })
  })

  it('is null without an overview', () => {
    expect(overviewBandwidth(undefined)).toBeNull()
  })
})

describe('freshestBandwidth', () => {
  const event = reading('2026-12-15T10:00:05Z', 10)
  const snapshot = reading('2026-12-15T10:00:30Z', 20)

  it('falls back to whichever side exists', () => {
    expect(freshestBandwidth(null, snapshot)).toBe(snapshot)
    expect(freshestBandwidth(event, null)).toBe(event)
    expect(freshestBandwidth(null, null)).toBeNull()
  })

  it('prefers the newer reading', () => {
    expect(freshestBandwidth(event, snapshot)).toBe(snapshot)
    expect(freshestBandwidth(reading('2026-12-15T10:00:35Z'), snapshot)?.ts).toBe(
      '2026-12-15T10:00:35Z',
    )
  })

  it('keeps the live event on a tie', () => {
    const tie = reading(snapshot.ts, 99)
    expect(freshestBandwidth(tie, snapshot)).toBe(tie)
  })

  it('ignores unparsable timestamps', () => {
    expect(freshestBandwidth(reading('garbage'), snapshot)).toBe(snapshot)
    expect(freshestBandwidth(event, reading('garbage'))).toBe(event)
  })
})

describe('nowToPoint', () => {
  it('keeps the time and both directions', () => {
    expect(nowToPoint(reading('2026-12-15T10:00:00Z', 3, 4))).toEqual({
      ts: '2026-12-15T10:00:00Z',
      rx_bps: 3,
      tx_bps: 4,
    })
  })
})
