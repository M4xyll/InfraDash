import { describe, expect, it } from 'vitest'

import { statusSegments } from './statusSegments'

describe('statusSegments', () => {
  it('lists non-zero statuses worst first with their share', () => {
    expect(statusSegments({ up: 6, down: 1, degraded: 0, unknown: 1, maintenance: 0 })).toEqual([
      { status: 'down', count: 1, share: 0.125 },
      { status: 'unknown', count: 1, share: 0.125 },
      { status: 'up', count: 6, share: 0.75 },
    ])
  })

  it('returns nothing for an empty or invalid breakdown', () => {
    expect(statusSegments({})).toEqual([])
    expect(statusSegments({ up: -2, down: Number.NaN })).toEqual([])
  })
})
