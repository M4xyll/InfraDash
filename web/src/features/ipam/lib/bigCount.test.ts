import { describe, expect, it } from 'vitest'

import { bitLength, formatCount, percentOf, powerOfTwo, sumCounts, toBigCount } from './bigCount'

describe('toBigCount', () => {
  it('accepts bigint, number and decimal strings', () => {
    expect(toBigCount('18446744073709551616')).toBe(2n ** 64n)
    expect(toBigCount(42)).toBe(42n)
    expect(toBigCount(7n)).toBe(7n)
  })

  it('rejects invalid values', () => {
    expect(toBigCount('1e5')).toBeNull()
    expect(toBigCount('-3')).toBeNull()
    expect(toBigCount(Number.NaN)).toBeNull()
    expect(toBigCount(null)).toBeNull()
  })
})

describe('powerOfTwo / bitLength', () => {
  it('detects exact powers of two', () => {
    expect(powerOfTwo(2n ** 64n)).toBe(64)
    expect(powerOfTwo(1n)).toBe(0)
    expect(powerOfTwo(6n)).toBeNull()
    expect(powerOfTwo(0n)).toBeNull()
    expect(bitLength(255n)).toBe(8)
  })
})

describe('formatCount', () => {
  it('groups safe integers in the locale', () => {
    expect(formatCount('65536', 'en').text).toBe('65,536')
    expect(formatCount(254, 'en')).toEqual({ text: '254', approximate: false, exact: '254' })
    // French groups with a narrow no-break space.
    expect(formatCount('65536', 'fr').text.replace(/\s/g, ' ')).toBe('65 536')
  })

  it('writes exact powers of two as 2ⁿ', () => {
    expect(formatCount('18446744073709551616', 'en')).toEqual({
      text: '2⁶⁴',
      approximate: false,
      exact: '18446744073709551616',
    })
    expect(formatCount(2n ** 128n, 'en').text).toBe('2¹²⁸')
  })

  it('approximates sizes just below a power of two', () => {
    const almost = (2n ** 64n - 12n).toString()
    expect(formatCount(almost, 'en')).toMatchObject({ text: '≈ 2⁶⁴', approximate: true })
  })

  it('falls back to scientific notation', () => {
    const value = 3n * 10n ** 20n + 12345n
    expect(formatCount(value, 'en').text).toBe('3 × 10²⁰')
    expect(formatCount(18_446_744_073_709_551_615n / 3n, 'en').text).toBe('6.15 × 10¹⁸')
  })

  it('renders missing values as an em dash', () => {
    expect(formatCount(undefined, 'en').text).toBe('—')
  })
})

describe('percentOf', () => {
  it('works for small numbers', () => {
    expect(percentOf(64, '256')).toBe(25)
    expect(percentOf(1, 3)).toBeCloseTo(33.333333, 5)
  })

  it('works for 128-bit wholes without overflow', () => {
    expect(percentOf(2n ** 63n, (2n ** 64n).toString())).toBe(50)
    expect(percentOf(10, '18446744073709551616')).toBe(0)
  })

  it('returns 0 for an empty whole', () => {
    expect(percentOf(5, '0')).toBe(0)
    expect(percentOf(5, 'oops')).toBe(0)
  })
})

describe('sumCounts', () => {
  it('adds mixed inputs', () => {
    expect(sumCounts(1, '2', 3n, null)).toBe(6n)
  })
})
