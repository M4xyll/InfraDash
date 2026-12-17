import { describe, expect, it } from 'vitest'

import type { AssetKind, AssetStatus, Overview, OverviewProblem } from '@/api/types'

import { composeByKind, proportionalSplit, unlistedLookups } from './composition'

const assets = (
  byKind: Record<AssetKind, number>,
  byStatus: Partial<Record<AssetStatus, number>>,
): Overview['assets'] => ({
  total: byKind.server + byKind.vm + byKind.container,
  by_kind: byKind,
  by_status: {
    up: 0,
    down: 0,
    degraded: 0,
    unknown: 0,
    maintenance: 0,
    monitoring_off: 0,
    ...byStatus,
  },
})

const problem = (kind: AssetKind, status: AssetStatus, id: string): OverviewProblem => ({
  id,
  kind,
  name: id,
  status,
  status_reason: '',
  status_changed_at: null,
  parent_name: null,
  location_name: null,
})

describe('proportionalSplit', () => {
  it('splits by largest remainder without exceeding capacities', () => {
    expect(proportionalSplit(2, [3, 5, 0])).toEqual([1, 1, 0])
    expect(proportionalSplit(10, [1, 1])).toEqual([1, 1])
    expect(proportionalSplit(0, [4, 4])).toEqual([0, 0])
  })

  it('always distributes the whole amount when it fits', () => {
    const split = proportionalSplit(7, [3, 3, 3])
    expect(split.reduce((a, b) => a + b, 0)).toBe(7)
    split.forEach((v) => expect(v).toBeLessThanOrEqual(3))
  })
})

describe('composeByKind', () => {
  it('places down and degraded exactly from the problems list', () => {
    const result = composeByKind(
      assets({ server: 4, vm: 6, container: 0 }, { up: 8, down: 1, degraded: 1 }),
      [problem('server', 'down', 's1'), problem('vm', 'degraded', 'v1')],
    )
    expect(result.map((r) => r.counts)).toEqual([
      { up: 3, down: 1, degraded: 0, unknown: 0, maintenance: 0, monitoring_off: 0 },
      { up: 5, down: 0, degraded: 1, unknown: 0, maintenance: 0, monitoring_off: 0 },
      { up: 0, down: 0, degraded: 0, unknown: 0, maintenance: 0, monitoring_off: 0 },
    ])
    expect(result.every((r) => r.exact)).toBe(true)
  })

  it('deduces unknown/maintenance when only one kind can hold them', () => {
    const result = composeByKind(
      assets({ server: 2, vm: 3, container: 0 }, { up: 2, down: 2, unknown: 1 }),
      [problem('server', 'down', 's1'), problem('server', 'down', 's2')],
    )
    expect(result[1]?.counts).toMatchObject({ up: 2, unknown: 1 })
    expect(result.every((r) => r.exact)).toBe(true)
  })

  it('estimates and flags the split across several kinds', () => {
    const result = composeByKind(
      assets({ server: 4, vm: 4, container: 0 }, { up: 6, unknown: 2 }),
      [],
    )
    expect(result[0]?.exact).toBe(false)
    expect(result[1]?.exact).toBe(false)
    expect((result[0]?.counts.unknown ?? 0) + (result[1]?.counts.unknown ?? 0)).toBe(2)
  })

  it('uses exact lookups when provided', () => {
    const result = composeByKind(
      assets({ server: 4, vm: 4, container: 0 }, { up: 6, unknown: 2 }),
      [],
      { server: { unknown: 0 }, vm: { unknown: 2 } },
    )
    expect(result[0]?.counts).toMatchObject({ up: 4, unknown: 0 })
    expect(result[1]?.counts).toMatchObject({ up: 2, unknown: 2 })
    expect(result.every((r) => r.exact)).toBe(true)
  })

  it('clamps inconsistent snapshots instead of producing negative counts', () => {
    const result = composeByKind(assets({ server: 1, vm: 0, container: 0 }, { down: 3 }), [
      problem('server', 'down', 'a'),
      problem('server', 'down', 'b'),
    ])
    expect(result[0]?.counts).toMatchObject({ down: 1, up: 0 })
  })
})

describe('unlistedLookups', () => {
  it('asks only when several kinds could hold unknown or maintenance assets', () => {
    const many = assets({ server: 2, vm: 2, container: 1 }, { up: 4, maintenance: 1 })
    expect(unlistedLookups(many, [])).toEqual([
      { kind: 'server', status: 'maintenance' },
      { kind: 'vm', status: 'maintenance' },
      { kind: 'container', status: 'maintenance' },
    ])
    expect(unlistedLookups(assets({ server: 3, vm: 0, container: 0 }, { unknown: 1 }), [])).toEqual(
      [],
    )
    expect(unlistedLookups(assets({ server: 2, vm: 2, container: 0 }, { up: 4 }), [])).toEqual([])
  })
})
