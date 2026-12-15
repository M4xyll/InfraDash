import { describe, expect, it } from 'vitest'

import type { BandwidthPoint } from '@/api/types'

import {
  chartMax,
  coveredSpan,
  frameEnd,
  niceCeil,
  seriesPaths,
  type ChartFrame,
} from './chartPaths'

const T0 = Date.parse('2026-12-15T12:00:00Z')
const pt = (s: number, rx: number, tx = 0): BandwidthPoint => ({
  ts: new Date(T0 + s * 1000).toISOString(),
  rx_bps: rx,
  tx_bps: tx,
})
const frame: ChartFrame = {
  from: T0,
  to: T0 + 100_000,
  max: 100,
  width: 100,
  height: 50,
  gapMs: 15_000,
}

describe('seriesPaths', () => {
  it('maps time to x and value to y (0 at the bottom)', () => {
    const wide = { ...frame, gapMs: 60_000 }
    const { line, end } = seriesPaths([pt(0, 0), pt(50, 50), pt(100, 100)], 'rx_bps', wide)
    expect(line).toBe('M0,50L50,25L100,0')
    expect(end).toEqual({ x: 100, y: 0 })
  })

  it('closes the area down to the baseline', () => {
    const { area } = seriesPaths([pt(0, 10), pt(10, 10)], 'rx_bps', frame)
    expect(area).toBe('M0,50L0,45L10,45L10,50L0,50Z')
  })

  it('breaks the line on gaps and skips points outside the domain', () => {
    const { line } = seriesPaths(
      [pt(-10, 1), pt(0, 0), pt(10, 0), pt(60, 0), pt(200, 0)],
      'rx_bps',
      frame,
    )
    expect(line).toBe('M0,50L10,50M60,50')
  })

  it('clamps values to the frame', () => {
    const { line } = seriesPaths([pt(0, -5), pt(10, 1_000)], 'rx_bps', frame)
    expect(line).toBe('M0,50L10,0')
  })

  it('returns empty paths without data', () => {
    expect(seriesPaths([], 'tx_bps', frame)).toEqual({ line: '', area: '', end: null })
  })
})

describe('chartMax', () => {
  it('uses the capacity when traffic is a meaningful share of it', () => {
    expect(chartMax([pt(0, 600e6)], 1e9)).toBe(1e9)
  })

  it('zooms on the traffic when the capacity dwarfs it', () => {
    expect(chartMax([pt(0, 10e6, 4e6)], 10e9)).toBe(20e6)
  })

  it('never collapses to zero', () => {
    expect(chartMax([], null)).toBe(1_000)
  })
})

describe('niceCeil', () => {
  it('rounds up to 1, 2, 2.5 or 5 times a power of ten', () => {
    expect(niceCeil(1)).toBe(1)
    expect(niceCeil(1.3)).toBe(2)
    expect(niceCeil(2.2)).toBe(2.5)
    expect(niceCeil(4100)).toBe(5000)
    expect(niceCeil(7e8)).toBe(1e9)
  })
})

describe('coveredSpan', () => {
  it('measures the samples inside the window only', () => {
    const points = [pt(-50, 1), pt(10, 1), pt(40, 1), pt(70, 1), pt(500, 1)]
    expect(coveredSpan(points, T0, T0 + 100_000)).toBe(60_000)
  })

  it('is zero with fewer than two samples in view', () => {
    expect(coveredSpan([], T0, T0 + 100_000)).toBe(0)
    expect(coveredSpan([pt(10, 1)], T0, T0 + 100_000)).toBe(0)
    expect(coveredSpan([pt(-10, 1), pt(200, 1)], T0, T0 + 100_000)).toBe(0)
  })

  it('skips unparsable timestamps', () => {
    const points = [{ ts: 'nope', rx_bps: 1, tx_bps: 1 }, pt(10, 1), pt(30, 1)]
    expect(coveredSpan(points, T0, T0 + 100_000)).toBe(20_000)
  })
})

describe('frameEnd', () => {
  it('is now unless the newest sample is ahead of it', () => {
    expect(frameEnd([pt(10, 1)], T0 + 20_000)).toBe(T0 + 20_000)
    expect(frameEnd([pt(10, 1), pt(30, 1)], T0 + 29_500)).toBe(T0 + 30_000)
  })

  it('is now without a usable sample', () => {
    expect(frameEnd([], T0)).toBe(T0)
    expect(frameEnd([{ ts: 'nope', rx_bps: 1, tx_bps: 1 }], T0)).toBe(T0)
  })
})
