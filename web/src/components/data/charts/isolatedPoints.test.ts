import { describe, expect, it } from 'vitest'

import { isIsolatedPoint } from './isolatedPoints'

const data = [{ w: null }, { w: 5 }, { w: null }, { w: 1 }, { w: 2 }, { w: 3 }]

describe('isIsolatedPoint', () => {
  it('marks a value between two gaps', () => {
    expect(isIsolatedPoint(data, 'w', 1)).toBe(true)
  })

  it('marks a lone value at either end of the series', () => {
    expect(isIsolatedPoint([{ w: 4 }], 'w', 0)).toBe(true)
    expect(isIsolatedPoint([{ w: null }, { w: 4 }], 'w', 1)).toBe(true)
  })

  it('leaves values that are part of a line alone', () => {
    expect(isIsolatedPoint(data, 'w', 3)).toBe(false)
    expect(isIsolatedPoint(data, 'w', 5)).toBe(false)
  })

  it('never marks a missing value', () => {
    expect(isIsolatedPoint(data, 'w', 0)).toBe(false)
    expect(isIsolatedPoint(data, 'w', 2)).toBe(false)
  })
})
