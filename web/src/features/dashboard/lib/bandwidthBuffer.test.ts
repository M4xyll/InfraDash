import { describe, expect, it } from 'vitest'

import type { BandwidthPoint } from '@/api/types'

import { appendSample, mergeSeries, toPoint, totalsSince, trimBefore } from './bandwidthBuffer'

const T0 = Date.parse('2026-12-15T12:00:00Z')
const pt = (offsetS: number, rx = offsetS, tx = 0): BandwidthPoint => ({
  ts: new Date(T0 + offsetS * 1000).toISOString(),
  rx_bps: rx,
  tx_bps: tx,
})
const offsets = (points: readonly BandwidthPoint[]) =>
  points.map((p) => (Date.parse(p.ts) - T0) / 1000)

describe('appendSample', () => {
  it('appends newer samples and trims the window', () => {
    let buf: readonly BandwidthPoint[] = []
    for (const s of [0, 5, 10, 15, 20]) buf = appendSample(buf, pt(s), { windowMs: 10_000 })
    expect(offsets(buf)).toEqual([10, 15, 20])
  })

  it('ignores stale and duplicate samples and keeps the same array', () => {
    const buf = [pt(0), pt(5)]
    expect(appendSample(buf, pt(5), { windowMs: 60_000 })).toBe(buf)
    expect(appendSample(buf, pt(2), { windowMs: 60_000 })).toBe(buf)
    expect(appendSample(buf, { ...pt(9), ts: 'nope' }, { windowMs: 60_000 })).toBe(buf)
  })

  it('moves the live edge instead of crowding a coarse series', () => {
    const history = [pt(-240), pt(-120), pt(0)]
    const opts = { windowMs: 86_400_000, stepMs: 120_000 }
    let buf = appendSample(history, pt(5, 50), opts)
    expect(offsets(buf)).toEqual([-240, -120, 0, 5])
    buf = appendSample(buf, pt(10, 70), opts)
    expect(offsets(buf)).toEqual([-240, -120, 0, 10])
    expect(buf.at(-1)?.rx_bps).toBe(70)
    buf = appendSample(buf, pt(125), opts)
    expect(offsets(buf)).toEqual([-240, -120, 0, 10, 125])
  })
})

describe('mergeSeries', () => {
  it('appends only the live samples newer than the history', () => {
    const merged = mergeSeries([pt(0), pt(5), pt(10)], [pt(5), pt(10), pt(15), pt(20)], {
      windowMs: 3_600_000,
      stepMs: 5_000,
    })
    expect(offsets(merged)).toEqual([0, 5, 10, 15, 20])
  })

  it('trims the merged series to the window ending at the newest point', () => {
    const merged = mergeSeries([pt(0), pt(30), pt(60)], [pt(90)], { windowMs: 45_000 })
    expect(offsets(merged)).toEqual([60, 90])
  })

  it('works without history', () => {
    expect(offsets(mergeSeries([], [pt(1), pt(2)], { windowMs: 60_000 }))).toEqual([1, 2])
  })
})

describe('helpers', () => {
  it('trimBefore keeps points at or after the bound', () => {
    expect(offsets(trimBefore([pt(0), pt(10), pt(20)], T0 + 10_000))).toEqual([10, 20])
    expect(trimBefore([pt(0)], T0 + 1)).toEqual([])
  })

  it('totalsSince sums in and out over the trailing span', () => {
    expect(totalsSince([pt(0, 1, 1), pt(10, 2, 2), pt(20, 3, 4)], 10_000)).toEqual([4, 7])
    expect(totalsSince([], 10_000)).toEqual([])
  })

  it('toPoint keeps the chart fields of a bandwidth event', () => {
    expect(
      toPoint({ ts: 'x', rx_bps: 1, tx_bps: 2, capacity_mbps: 3, usage_pct: 4 } as never),
    ).toEqual({ ts: 'x', rx_bps: 1, tx_bps: 2 })
  })
})
