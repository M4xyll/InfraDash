import { describe, expect, it } from 'vitest'

import { bucketOptionsFor, bucketResults, summarizeBuckets } from './availability'

const END = Date.parse('2026-12-15T12:00:00Z')
const at = (minutesAgo: number) => new Date(END - minutesAgo * 60_000).toISOString()

describe('bucketResults', () => {
  const options = { end: END, durationMs: 60 * 60_000, buckets: 4 } // 15-minute bars

  it('returns one empty bucket per bar without data', () => {
    const buckets = bucketResults([], options)
    expect(buckets).toHaveLength(4)
    expect(buckets.every((b) => b.state === 'empty' && b.uptimePct === null)).toBe(true)
    expect(buckets[0]?.start).toBe(END - 60 * 60_000)
    expect(buckets[3]?.end).toBe(END)
  })

  it('marks a bar green when every check passed and red when one failed', () => {
    const buckets = bucketResults(
      [
        { ts: at(55), ok: true },
        { ts: at(50), ok: true },
        { ts: at(40), ok: true },
        { ts: at(35), ok: false },
        { ts: at(5), ok: true },
      ],
      options,
    )
    expect(buckets.map((b) => b.state)).toEqual(['up', 'down', 'empty', 'up'])
    expect(buckets[1]).toMatchObject({ total: 2, failed: 1, uptimePct: 50 })
  })

  it('puts a point on a boundary in the later bar and keeps the window end', () => {
    const buckets = bucketResults(
      [
        { ts: at(45), ok: false },
        { ts: at(0), ok: true },
      ],
      options,
    )
    expect(buckets[0]?.total).toBe(0)
    expect(buckets[1]?.failed).toBe(1)
    expect(buckets[3]?.total).toBe(1)
  })

  it('ignores points outside the window and invalid timestamps', () => {
    const buckets = bucketResults(
      [
        { ts: at(61), ok: false },
        { ts: new Date(END + 1000).toISOString(), ok: false },
        { ts: 'not-a-date', ok: false },
      ],
      options,
    )
    expect(summarizeBuckets(buckets).total).toBe(0)
  })

  it('sizes the strip from the time range', () => {
    expect(bucketOptionsFor('24h', END)).toEqual({
      end: END,
      durationMs: 86_400_000,
      buckets: 96,
    })
  })
})

describe('summarizeBuckets', () => {
  it('aggregates uptime and counts red and grey bars', () => {
    const buckets = bucketResults(
      [
        { ts: at(50), ok: true },
        { ts: at(49), ok: true },
        { ts: at(30), ok: false },
        { ts: at(29), ok: true },
      ],
      { end: END, durationMs: 60 * 60_000, buckets: 4 },
    )
    expect(summarizeBuckets(buckets)).toEqual({
      total: 4,
      failed: 1,
      uptimePct: 75,
      downBuckets: 1,
      emptyBuckets: 2,
    })
  })
})
