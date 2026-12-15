import { describe, expect, it } from 'vitest'

import { fillTimeline, timelineTotals } from './timeline'

const TODAY = Date.parse('2026-12-15T15:00:00Z')

describe('fillTimeline', () => {
  it('returns consecutive days ending today, filling gaps with zero', () => {
    const days = fillTimeline(
      [
        { day: '2026-12-15', attacks: 2, peak_bps: 5e9 },
        { day: '2026-12-13', attacks: 1, peak_bps: null },
      ],
      TODAY,
      4,
    )
    expect(days).toEqual([
      { day: '2026-12-12', attacks: 0, peak_bps: null },
      { day: '2026-12-13', attacks: 1, peak_bps: null },
      { day: '2026-12-14', attacks: 0, peak_bps: null },
      { day: '2026-12-15', attacks: 2, peak_bps: 5e9 },
    ])
  })

  it('defaults to 30 days, crosses months and ignores malformed days', () => {
    const days = fillTimeline([{ day: 'yesterday', attacks: 9, peak_bps: 1 }], TODAY)
    expect(days).toHaveLength(30)
    expect(days[0]?.day).toBe('2026-11-16')
    expect(days.every((d) => d.attacks === 0)).toBe(true)
  })

  it('follows the server when its last day is ahead of the local clock', () => {
    const days = fillTimeline([{ day: '2026-12-16', attacks: 1, peak_bps: 1 }], TODAY, 2)
    expect(days.map((d) => d.day)).toEqual(['2026-12-15', '2026-12-16'])
  })
})

describe('timelineTotals', () => {
  it('sums attacks, counts active days and finds the peak', () => {
    expect(
      timelineTotals([
        { day: 'a', attacks: 2, peak_bps: 3e9 },
        { day: 'b', attacks: 0, peak_bps: null },
        { day: 'c', attacks: 1, peak_bps: 8e9 },
      ]),
    ).toEqual({ attacks: 3, activeDays: 2, peak: 8e9 })
  })
})
