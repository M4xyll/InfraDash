import { describe, expect, it } from 'vitest'

import { computeBackoff } from './backoff'

const opts = { baseMs: 1000, maxMs: 30_000 }

describe('computeBackoff', () => {
  it('doubles per attempt within [cap/2, cap]', () => {
    expect(computeBackoff(0, opts, () => 0)).toBe(500)
    expect(computeBackoff(0, opts, () => 1)).toBe(1000)
    expect(computeBackoff(3, opts, () => 0)).toBe(4000)
    expect(computeBackoff(3, opts, () => 0.5)).toBe(6000)
  })

  it('is capped', () => {
    expect(computeBackoff(10, opts, () => 1)).toBe(30_000)
    expect(computeBackoff(1000, opts, () => 0)).toBe(15_000)
  })

  it('treats negative attempts as the first one', () => {
    expect(computeBackoff(-5, opts, () => 1)).toBe(1000)
  })
})
