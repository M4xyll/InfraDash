import { describe, expect, it } from 'vitest'

import { capacityLayout, typeBreakdown } from './capacity'

const TiB = 1024 ** 4

describe('capacityLayout', () => {
  it('uses the total as the scale when nothing is overcommitted', () => {
    const layout = capacityLayout({ total: 4 * TiB, used: TiB, allocated: 2 * TiB })
    expect(layout).toMatchObject({
      scale: 4 * TiB,
      usedPct: 25,
      allocatedPct: 50,
      totalPct: 100,
      usedOfTotal: 25,
      allocatedOfTotal: 50,
      overcommitted: false,
      overcommitBytes: 0,
      freeBytes: 3 * TiB,
    })
  })

  it('extends the scale past the total when allocations overcommit', () => {
    const layout = capacityLayout({ total: 2 * TiB, used: TiB, allocated: 3 * TiB })
    expect(layout.scale).toBe(3 * TiB)
    expect(layout.totalPct).toBeCloseTo(66.667, 2)
    expect(layout.allocatedPct).toBe(100)
    expect(layout.allocatedOfTotal).toBe(150)
    expect(layout).toMatchObject({ overcommitted: true, overcommitBytes: TiB })
  })

  it('copes with missing or invalid numbers', () => {
    expect(capacityLayout({ total: 0, used: 0 })).toMatchObject({
      scale: 0,
      usedPct: 0,
      usedOfTotal: null,
      overcommitted: false,
    })
    expect(capacityLayout({ total: null, used: Number.NaN, allocated: -5 }).scale).toBe(0)
    // Used above total (stale report): the bar still fits.
    expect(capacityLayout({ total: 100, used: 120 }).usedPct).toBe(100)
  })
})

describe('typeBreakdown', () => {
  it('sorts by capacity and computes shares', () => {
    const rows = typeBreakdown([
      { type: 'nfs', total_bytes: 100, used_bytes: 50, pools: 1 },
      { type: 'zfs', total_bytes: 300, used_bytes: 30, pools: 2 },
      { type: 'ceph', total_bytes: 0, used_bytes: 0, pools: 0 },
    ])
    expect(rows.map((r) => r.type)).toEqual(['zfs', 'nfs'])
    expect(rows[0]).toMatchObject({ usedPct: 10, sharePct: 75, barPct: 100 })
    expect(rows[1]).toMatchObject({ usedPct: 50, sharePct: 25 })
    expect(rows[1]?.barPct).toBeCloseTo(33.333, 2)
  })

  it('keeps empty pools of a type and never divides by zero', () => {
    const rows = typeBreakdown([{ type: 'dir', total_bytes: 0, used_bytes: 0, pools: 3 }])
    expect(rows[0]).toMatchObject({ usedPct: 0, sharePct: 0, barPct: 0 })
  })
})
