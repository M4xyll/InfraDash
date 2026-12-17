import { describe, expect, it } from 'vitest'

import type { EnergyDaily } from '@/api/types'

import { dailyStats, toDailyPoints } from './dailyChart'

const daily: EnergyDaily = {
  month: '2026-12',
  asset_id: null,
  days: [
    { day: '2026-12-01', kwh: 4, costs: [{ currency: 'EUR', amount: 0.8 }] },
    { day: '2026-12-02', kwh: 0, costs: [] },
    { day: '2026-12-03', kwh: 8, costs: [{ currency: 'EUR', amount: 1.6 }] },
    { day: '2026-12-04', kwh: 0, costs: [] },
  ],
  total_kwh: 12,
  costs: [{ currency: 'EUR', amount: 2.4 }],
}

describe('toDailyPoints', () => {
  it('maps days to bars and blanks the days to come', () => {
    const points = toDailyPoints(daily, '2026-12-03')
    expect(points.map((p) => [p.dom, p.kwh])).toEqual([
      [1, 4],
      [2, 0],
      [3, 8],
      [4, null],
    ])
    expect(points[0]?.costs).toEqual([{ currency: 'EUR', amount: 0.8 }])
  })

  it('keeps every day of a past month', () => {
    expect(toDailyPoints(daily, '2027-01-15').every((p) => p.kwh !== null)).toBe(true)
  })
})

describe('dailyStats', () => {
  it('averages over the days with consumption', () => {
    const stats = dailyStats(toDailyPoints(daily, '2026-12-17'))
    expect(stats.activeDays).toBe(2)
    expect(stats.averageKwh).toBe(6)
    expect(stats.peak?.day).toBe('2026-12-03')
  })

  it('has no peak nor average without consumption', () => {
    expect(dailyStats([])).toEqual({ activeDays: 0, peak: null, averageKwh: null })
  })
})
