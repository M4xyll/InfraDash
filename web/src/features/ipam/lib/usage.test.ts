import { describe, expect, it } from 'vitest'

import { freeCount, MIN_VISIBLE_PCT, usageSegments, usedCount } from './usage'

describe('usageSegments', () => {
  it('splits a /24 into proportional segments', () => {
    const segments = usageSegments({
      size: '256',
      assigned: 64,
      reserved: 32,
      dhcp: 0,
      deprecated: 0,
    })
    expect(segments.map((s) => s.key)).toEqual(['assigned', 'reserved'])
    expect(segments[0]).toMatchObject({ count: 64, pct: 25, displayPct: 25 })
    expect(segments[1]).toMatchObject({ count: 32, pct: 12.5, displayPct: 12.5 })
  })

  it('gives tiny IPv6 usage a visible width', () => {
    const segments = usageSegments({
      size: '18446744073709551616',
      assigned: 3,
      reserved: 1,
      dhcp: 0,
    })
    expect(segments).toHaveLength(2)
    segments.forEach((s) => {
      expect(s.pct).toBeLessThan(0.001)
      expect(s.displayPct).toBeCloseTo(MIN_VISIBLE_PCT, 5)
    })
  })

  it('never overflows 100% once minimum widths are applied', () => {
    const segments = usageSegments({ size: '4', assigned: 4, reserved: 0, dhcp: 0, deprecated: 0 })
    expect(segments[0]?.displayPct).toBe(100)
    const mixed = usageSegments({ size: '100', assigned: 98, reserved: 1, dhcp: 1, deprecated: 0 })
    const total = mixed.reduce((acc, s) => acc + s.displayPct, 0)
    expect(total).toBeLessThanOrEqual(100.0001)
    expect(mixed.every((s) => s.displayPct > 0)).toBe(true)
  })

  it('measures against the usable size when given, like utilization_pct', () => {
    const full = usageSegments({ size: '4', assigned: 2, reserved: 0, dhcp: 0 }, 2n)
    expect(full[0]).toMatchObject({ pct: 100, displayPct: 100 })
    // Without it (or with a meaningless one) the raw size is the whole.
    expect(usageSegments({ size: '4', assigned: 2, reserved: 0, dhcp: 0 })[0]?.pct).toBe(50)
    expect(usageSegments({ size: '4', assigned: 2, reserved: 0, dhcp: 0 }, 0n)[0]?.pct).toBe(50)
  })

  it('returns nothing for an empty subnet', () => {
    expect(
      usageSegments({ size: '256', assigned: 0, reserved: 0, dhcp: 0, deprecated: 0 }),
    ).toEqual([])
    expect(usageSegments({ size: '0', assigned: 0, reserved: 0, dhcp: 0 })).toEqual([])
  })
})

describe('counts', () => {
  it('sums used addresses', () => {
    expect(usedCount({ size: '256', assigned: 10, reserved: 2, dhcp: 5, deprecated: 1 })).toBe(18n)
  })

  it('prefers the server free count, else derives it', () => {
    expect(freeCount({ size: '256', assigned: 10, reserved: 0, dhcp: 0, free: '244' })).toBe(244n)
    expect(freeCount({ size: '256', assigned: 10, reserved: 6, dhcp: 0 })).toBe(240n)
    expect(freeCount({ size: '4', assigned: 10, reserved: 0, dhcp: 0 })).toBe(0n)
    expect(
      freeCount({ size: '18446744073709551616', assigned: 1, reserved: 0, dhcp: 0, free: 'bad' }),
    ).toBe(18446744073709551615n)
  })
})
