import { describe, expect, it } from 'vitest'

import { MAX_POINTS, mergeSeed, pushSample, type RatePoint } from './rollingBuffer'

const T0 = Date.parse('2026-12-15T12:00:00Z')
const iso = (secondsAfter: number) => new Date(T0 + secondsAfter * 1000).toISOString()
const sample = (s: number, rx = 100, tx = 50) => ({ ts: iso(s), rx_bps: rx, tx_bps: tx })
const WINDOW = 60_000 // one minute keeps the fixtures short

describe('pushSample', () => {
  it('appends newer samples and trims the window', () => {
    let buffer: readonly RatePoint[] = []
    for (let s = 0; s <= 70; s += 5) buffer = pushSample(buffer, sample(s), WINDOW)
    expect(buffer[0]?.ts).toBe(iso(10))
    expect(buffer[buffer.length - 1]?.ts).toBe(iso(70))
    expect(buffer).toHaveLength(13)
  })

  it('returns the same array for stale, duplicate or invalid samples', () => {
    const buffer = pushSample([], sample(10), WINDOW)
    expect(pushSample(buffer, sample(10), WINDOW)).toBe(buffer)
    expect(pushSample(buffer, sample(5), WINDOW)).toBe(buffer)
    expect(pushSample(buffer, { ts: 'nope', rx_bps: 1, tx_bps: 1 }, WINDOW)).toBe(buffer)
    expect(pushSample(buffer, { ts: iso(20), rx_bps: Number.NaN, tx_bps: 1 }, WINDOW)).toBe(buffer)
  })

  it('clamps negative rates and caps the length', () => {
    const first = pushSample([], sample(0, -5, -1), WINDOW)
    expect(first[0]).toMatchObject({ rx_bps: 0, tx_bps: 0 })
    let buffer: readonly RatePoint[] = []
    for (let i = 0; i < MAX_POINTS + 20; i++) {
      buffer = pushSample(
        buffer,
        { ts: new Date(T0 + i * 10).toISOString(), rx_bps: 1, tx_bps: 1 },
        WINDOW,
      )
    }
    expect(buffer).toHaveLength(MAX_POINTS)
  })
})

describe('mergeSeed', () => {
  it('sorts, de-duplicates and lets live points win', () => {
    const live = pushSample([], sample(30, 999, 999), WINDOW)
    const merged = mergeSeed(
      [sample(30), sample(20), sample(10), sample(20)],
      live,
      T0 + 40_000,
      WINDOW,
    )
    expect(merged.map((p) => p.ts)).toEqual([iso(10), iso(20), iso(30)])
    expect(merged[2]?.rx_bps).toBe(999)
  })

  it('keeps only the window ending now (or at the newest point)', () => {
    const merged = mergeSeed([sample(0), sample(50), sample(100)], [], T0 + 100_000, WINDOW)
    expect(merged.map((p) => p.ts)).toEqual([iso(50), iso(100)])
    const ahead = mergeSeed([sample(0), sample(100)], [], T0, WINDOW)
    expect(ahead.map((p) => p.ts)).toEqual([iso(100)])
  })
})
