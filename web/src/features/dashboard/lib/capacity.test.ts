import { describe, expect, it } from 'vitest'

import { capacityPct, parseCount, thresholdTone } from './capacity'

describe('capacityPct', () => {
  it('converts Mbps capacities to a percentage of bits per second', () => {
    expect(capacityPct(500_000_000, 1_000)).toBe(50)
    expect(capacityPct(2_000_000_000, 1_000)).toBe(200)
  })

  it('has no ratio without a capacity or a value', () => {
    expect(capacityPct(1_000, 0)).toBeNull()
    expect(capacityPct(1_000, null)).toBeNull()
    expect(capacityPct(null, 1_000)).toBeNull()
  })
})

describe('parseCount', () => {
  it('parses decimal strings and numbers', () => {
    expect(parseCount('4096')).toBe(4096)
    expect(parseCount(12)).toBe(12)
  })

  it('rejects anything else', () => {
    expect(parseCount('12abc')).toBeNull()
    expect(parseCount('-1')).toBeNull()
    expect(parseCount(undefined)).toBeNull()
  })
})

describe('thresholdTone', () => {
  it('stays neutral below the warning threshold', () => {
    expect(thresholdTone(40, 80)).toBe('neutral')
    expect(thresholdTone(null, 80)).toBe('neutral')
  })

  it('warns then alerts', () => {
    expect(thresholdTone(80, 80)).toBe('degraded')
    expect(thresholdTone(96, 80)).toBe('down')
    expect(thresholdTone(90, 80, 90)).toBe('down')
  })
})
