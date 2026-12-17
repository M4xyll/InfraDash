import { describe, expect, it } from 'vitest'

import type { OverviewProblem } from '@/api/types'

import { healthTone, secondsSince, sortProblems, summarizeFleet } from './fleet'

const problem = (over: Partial<OverviewProblem>): OverviewProblem => ({
  id: over.name ?? 'id',
  kind: 'server',
  name: 'a',
  status: 'down',
  status_reason: '',
  status_changed_at: null,
  parent_name: null,
  location_name: null,
  ...over,
})

describe('summarizeFleet', () => {
  it('counts problems and picks the worst health', () => {
    const s = summarizeFleet({ up: 8, down: 1, degraded: 2, unknown: 1, maintenance: 0 }, 12)
    expect(s).toMatchObject({ total: 12, up: 8, problems: 3, health: 'down' })
  })

  it('reports degraded when nothing is down', () => {
    expect(summarizeFleet({ up: 3, degraded: 1 }, 4).health).toBe('degraded')
  })

  it('treats an empty fleet as its own state', () => {
    expect(summarizeFleet({}, 0).health).toBe('empty')
    expect(summarizeFleet({ up: 2 }, 2).health).toBe('operational')
  })

  it('is operational only when every asset is up', () => {
    const s = summarizeFleet({ up: 1, down: 0, degraded: 0, unknown: 7, maintenance: 0 }, 8)
    expect(s).toMatchObject({ health: 'partial', up: 1, unknown: 7, problems: 0 })
    expect(s.notUp).toEqual([{ status: 'unknown', count: 7 }])
    expect(summarizeFleet({ up: 4, maintenance: 1 }, 5).health).toBe('partial')
    // Assets missing from the per-status counts are unknown, not up.
    expect(summarizeFleet({ up: 4 }, 5)).toMatchObject({ health: 'partial', unknown: 1 })
    expect(summarizeFleet({ up: 5 }, 5).notUp).toEqual([])
  })

  it('lists the non-up statuses worst first', () => {
    const s = summarizeFleet({ up: 1, unknown: 2, down: 1, maintenance: 1 }, 5)
    expect(s.notUp.map((p) => p.status)).toEqual(['down', 'unknown', 'maintenance'])
  })

  it('ignores negative and non-finite counts', () => {
    const s = summarizeFleet({ up: Number.NaN, down: -3 }, Number.POSITIVE_INFINITY)
    expect(s).toMatchObject({ total: 0, up: 0, down: 0, health: 'empty' })
  })
})

describe('summarizeFleet without unmonitored assets', () => {
  it('does not let unmonitored assets turn an up fleet partial', () => {
    const f = summarizeFleet({ up: 15, monitoring_off: 5 }, 20)
    expect(f.health).toBe('operational')
    expect(f.total).toBe(15)
    expect(f.up).toBe(15)
    expect(f.unmonitored).toBe(5)
    expect(f.monitoring_off).toBe(0)
    expect(f.notUp).toEqual([])
  })
})

describe('healthTone', () => {
  it('maps health to status tones', () => {
    expect(healthTone('down')).toBe('down')
    expect(healthTone('degraded')).toBe('degraded')
    expect(healthTone('operational')).toBe('up')
    expect(healthTone('partial')).toBe('unknown')
    expect(healthTone('empty')).toBe('neutral')
  })
})

describe('secondsSince', () => {
  const now = Date.parse('2026-12-15T12:00:00Z')
  it('counts whole seconds and clamps future dates', () => {
    expect(secondsSince('2026-12-15T11:58:30Z', now)).toBe(90)
    expect(secondsSince('2026-12-15T12:05:00Z', now)).toBe(0)
    expect(secondsSince(null, now)).toBe(0)
  })
})

describe('sortProblems', () => {
  it('puts down first, then the oldest outage, then by name', () => {
    const sorted = sortProblems([
      problem({ name: 'deg', status: 'degraded', status_changed_at: '2026-01-01T00:00:00Z' }),
      problem({ name: 'b', status_changed_at: '2026-12-15T10:00:00Z' }),
      problem({ name: 'no-date', status_changed_at: null }),
      problem({ name: 'a', status_changed_at: '2026-12-15T09:00:00Z' }),
      problem({ name: 'c', status_changed_at: '2026-12-15T10:00:00Z' }),
    ])
    expect(sorted.map((p) => p.name)).toEqual(['a', 'b', 'c', 'no-date', 'deg'])
  })
})
