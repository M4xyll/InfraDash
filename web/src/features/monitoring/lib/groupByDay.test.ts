import { describe, expect, it } from 'vitest'

import { groupByDay, relativeDay } from './groupByDay'

const local = (d: number, h: number) => new Date(2026, 11, d, h, 30).toISOString()

describe('groupByDay', () => {
  it('groups consecutive items by local day, keeping order', () => {
    const items = [
      { id: 1, at: local(15, 23) },
      { id: 2, at: local(15, 0) },
      { id: 3, at: local(14, 12) },
      { id: 4, at: 'garbage' },
      { id: 5, at: local(12, 8) },
    ]
    const groups = groupByDay(items, (i) => i.at)
    expect(groups.map((g) => [g.day, g.items.map((i) => i.id)])).toEqual([
      ['2026-12-15', [1, 2]],
      ['2026-12-14', [3]],
      ['2026-12-12', [5]],
    ])
  })

  it('returns no group for an empty list', () => {
    expect(groupByDay([], () => '')).toEqual([])
  })
})

describe('relativeDay', () => {
  const now = new Date(2026, 11, 1, 9, 0).getTime()
  it('names today and yesterday across a month boundary', () => {
    expect(relativeDay('2026-12-01', now)).toBe('today')
    expect(relativeDay('2026-11-30', now)).toBe('yesterday')
    expect(relativeDay('2026-11-29', now)).toBeNull()
  })
})
