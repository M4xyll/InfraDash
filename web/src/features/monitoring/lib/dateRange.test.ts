import { describe, expect, it } from 'vitest'

import { dayRangeParams, dayToTimestamp, daysAgo, isDay, parseDayRange, toDay } from './dateRange'

describe('isDay', () => {
  it('accepts real calendar days only', () => {
    expect(isDay('2026-12-15')).toBe(true)
    expect(isDay('2024-02-29')).toBe(true)
    expect(isDay('2026-02-31')).toBe(false)
    expect(isDay('2026-1-5')).toBe(false)
    expect(isDay('')).toBe(false)
    expect(isDay(null)).toBe(false)
  })
})

describe('dayToTimestamp', () => {
  it('returns the local start and end of the day', () => {
    const start = new Date(dayToTimestamp('2026-12-15', 'start') ?? '')
    const end = new Date(dayToTimestamp('2026-12-15', 'end') ?? '')
    expect([start.getDate(), start.getHours(), start.getMinutes()]).toEqual([15, 0, 0])
    expect([end.getDate(), end.getHours(), end.getMinutes(), end.getSeconds()]).toEqual([
      15, 23, 59, 59,
    ])
  })

  it('rejects invalid days', () => {
    expect(dayToTimestamp('nope', 'start')).toBeUndefined()
  })
})

describe('toDay / daysAgo', () => {
  it('formats local days and walks back across months', () => {
    const now = new Date(2026, 11, 3, 10, 0).getTime()
    expect(toDay(now)).toBe('2026-12-03')
    expect(daysAgo(0, now)).toBe('2026-12-03')
    expect(daysAgo(6, now)).toBe('2026-11-27')
  })
})

describe('parseDayRange / dayRangeParams', () => {
  it('drops invalid values and swaps reversed bounds', () => {
    expect(parseDayRange('2026-12-15', 'garbage')).toEqual({ from: '2026-12-15', to: null })
    expect(parseDayRange('2026-12-15', '2026-12-01')).toEqual({
      from: '2026-12-01',
      to: '2026-12-15',
    })
  })

  it('builds API params only for set bounds', () => {
    expect(dayRangeParams({ from: null, to: null })).toEqual({ from: undefined, to: undefined })
    const params = dayRangeParams({ from: '2026-12-01', to: null })
    expect(params.from).toBe(dayToTimestamp('2026-12-01', 'start'))
    expect(params.to).toBeUndefined()
  })
})
