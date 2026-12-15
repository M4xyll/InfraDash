import { describe, expect, it } from 'vitest'

import { dayPart, greetingName } from './greeting'

describe('dayPart', () => {
  it('splits the day at 5, 12 and 18', () => {
    expect(dayPart(0)).toBe('night')
    expect(dayPart(4)).toBe('night')
    expect(dayPart(5)).toBe('morning')
    expect(dayPart(11)).toBe('morning')
    expect(dayPart(12)).toBe('afternoon')
    expect(dayPart(17)).toBe('afternoon')
    expect(dayPart(18)).toBe('evening')
    expect(dayPart(23)).toBe('evening')
  })

  it('wraps out-of-range hours', () => {
    expect(dayPart(24)).toBe('night')
    expect(dayPart(-1)).toBe('evening')
  })
})

describe('greetingName', () => {
  it('prefers the first word of the display name', () => {
    expect(greetingName({ display_name: '  Ada Lovelace ', username: 'ada' })).toBe('Ada')
  })

  it('falls back to the username, then to nothing', () => {
    expect(greetingName({ display_name: '', username: 'ops' })).toBe('ops')
    expect(greetingName({ display_name: ' ', username: ' ' })).toBeNull()
    expect(greetingName(null)).toBeNull()
  })
})
