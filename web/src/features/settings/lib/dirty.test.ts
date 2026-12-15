import { describe, expect, it } from 'vitest'

import { countDirty } from './dirty'

describe('countDirty', () => {
  it('counts nested dirty leaves', () => {
    expect(countDirty({})).toBe(0)
    expect(
      countDirty({ instance: { name: true, public_url: false }, audit: { retention_days: true } }),
    ).toBe(2)
    expect(countDirty({ list: [true, false, { a: true }] })).toBe(2)
    expect(countDirty(undefined)).toBe(0)
  })
})
