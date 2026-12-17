import { describe, expect, it } from 'vitest'

import {
  dayAsLocalDate,
  isDay,
  isMonth,
  monthAsLocalDate,
  previousDay,
  shiftMonth,
  utcDayOf,
  utcMonthOf,
} from './months'

describe('UTC calendar', () => {
  it('reads the UTC month and day of an instant', () => {
    const lateEvening = Date.parse('2026-11-30T23:30:00Z')
    expect(utcMonthOf(lateEvening)).toBe('2026-11')
    expect(utcDayOf(lateEvening)).toBe('2026-11-30')
  })

  it('validates months and real days', () => {
    expect(isMonth('2026-12')).toBe(true)
    expect(isMonth('2026-13')).toBe(false)
    expect(isMonth('2026-1')).toBe(false)
    expect(isMonth(null)).toBe(false)
    expect(isDay('2024-02-29')).toBe(true)
    expect(isDay('2026-02-29')).toBe(false)
    expect(isDay('2026-04-31')).toBe(false)
    expect(isDay('2026-4-1')).toBe(false)
    expect(isDay('')).toBe(false)
  })

  it('shifts months across years', () => {
    expect(shiftMonth('2026-12', 1)).toBe('2027-01')
    expect(shiftMonth('2027-01', -1)).toBe('2026-12')
    expect(shiftMonth('2026-05', -17)).toBe('2024-12')
    expect(shiftMonth('bad', 1)).toBe('bad')
  })

  it('returns the previous day across months and leap years', () => {
    expect(previousDay('2026-07-01')).toBe('2026-06-30')
    expect(previousDay('2024-03-01')).toBe('2024-02-29')
    expect(previousDay('2027-01-01')).toBe('2026-12-31')
    expect(previousDay('nope')).toBe('nope')
  })

  it('builds local noon dates for display', () => {
    const d = dayAsLocalDate('2026-03-09')
    expect([d.getFullYear(), d.getMonth(), d.getDate(), d.getHours()]).toEqual([2026, 2, 9, 12])
    const m = monthAsLocalDate('2026-12')
    expect([m.getFullYear(), m.getMonth(), m.getDate()]).toEqual([2026, 11, 1])
  })
})
