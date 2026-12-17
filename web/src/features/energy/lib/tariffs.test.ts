import { describe, expect, it } from 'vitest'

import type { EnergyNamedRef, EnergyTariff } from '@/api/types'

import { DEFAULT_GROUP_KEY, groupTariffs, tariffPeriod } from './tariffs'

const PARIS: EnergyNamedRef = { id: 'loc-paris', name: 'paris' }
const BERLIN: EnergyNamedRef = { id: 'loc-berlin', name: 'Berlin' }

function tariff(
  id: string,
  location: EnergyNamedRef | null,
  effective_from: string,
  extra: Partial<EnergyTariff> = {},
): EnergyTariff {
  return {
    id,
    location,
    currency: 'EUR',
    price_per_kwh: 0.2,
    effective_from,
    effective_to: null,
    current: false,
    notes: '',
    created_at: '2026-01-01T00:00:00Z',
    updated_at: '2026-01-01T00:00:00Z',
    ...extra,
  }
}

describe('groupTariffs', () => {
  it('puts the default tariff first, then locations by name, newest first', () => {
    const groups = groupTariffs([
      tariff('p1', PARIS, '2025-01-01'),
      tariff('d1', null, '2024-01-01'),
      tariff('b1', BERLIN, '2026-01-01', { current: true }),
      tariff('p2', PARIS, '2026-06-01', { current: true }),
      tariff('d2', null, '2026-01-01', { current: true }),
    ])
    expect(groups.map((g) => g.key)).toEqual([DEFAULT_GROUP_KEY, 'loc-berlin', 'loc-paris'])
    expect(groups[0]?.location).toBeNull()
    expect(groups[0]?.tariffs.map((t) => t.id)).toEqual(['d2', 'd1'])
    expect(groups[2]?.tariffs.map((t) => t.id)).toEqual(['p2', 'p1'])
    expect(groups[2]?.current?.id).toBe('p2')
  })

  it('orders tariffs of the same day by creation, newest first', () => {
    const [group] = groupTariffs([
      tariff('old', PARIS, '2026-01-01', { created_at: '2026-01-01T00:00:00Z' }),
      tariff('new', PARIS, '2026-01-01', { created_at: '2026-02-01T00:00:00Z' }),
    ])
    expect(group?.tariffs.map((t) => t.id)).toEqual(['new', 'old'])
    expect(group?.current).toBeNull()
  })

  it('returns no group without tariffs', () => {
    expect(groupTariffs([])).toEqual([])
  })
})

describe('tariffPeriod', () => {
  it('tells current, upcoming and past tariffs apart', () => {
    expect(tariffPeriod(tariff('a', null, '2026-01-01', { current: true }), '2026-12-17')).toBe(
      'current',
    )
    expect(tariffPeriod(tariff('b', null, '2027-01-01'), '2026-12-17')).toBe('upcoming')
    expect(tariffPeriod(tariff('c', null, '2025-01-01'), '2026-12-17')).toBe('past')
  })
})
