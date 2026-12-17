import { describe, expect, it } from 'vitest'

import type { EnergyTariff } from '@/api/types'

import {
  buildTariffSchema,
  hasAtMostSixDecimals,
  tariffDefaults,
  tariffIssues,
  toCreateTariffRequest,
  toUpdateTariffRequest,
  type TariffFormValues,
} from './tariffForm'

const TODAY = '2026-12-17'

const tariff: EnergyTariff = {
  id: 't1',
  location: { id: 'loc', name: 'Paris' },
  currency: 'EUR',
  price_per_kwh: 0.2516,
  effective_from: '2026-01-01',
  effective_to: null,
  current: true,
  notes: 'EDF',
  created_at: '2026-01-01T00:00:00Z',
  updated_at: '2026-01-01T00:00:00Z',
}

const valid = (patch: Partial<TariffFormValues> = {}): TariffFormValues => ({
  ...tariffDefaults(null, { today: TODAY, currency: 'EUR' }),
  price_per_kwh: 0.2,
  ...patch,
})

const paths = (issues: { path: (string | number)[]; message: string }[]) =>
  Object.fromEntries(issues.map((i) => [i.path.join('.'), i.message]))

describe('hasAtMostSixDecimals', () => {
  it('compares as the server rounds', () => {
    expect(hasAtMostSixDecimals(0.251634)).toBe(true)
    expect(hasAtMostSixDecimals(0.1 + 0.2)).toBe(false)
    expect(hasAtMostSixDecimals(0.2516341)).toBe(false)
    expect(hasAtMostSixDecimals(12)).toBe(true)
  })
})

describe('tariffDefaults', () => {
  it('presets a new tariff for a scope, starting today', () => {
    expect(tariffDefaults(null, { today: TODAY })).toEqual({
      scope: 'default',
      location_id: null,
      currency: '',
      price_per_kwh: null,
      effective_from: TODAY,
      notes: '',
    })
    expect(
      tariffDefaults(null, {
        today: TODAY,
        location: { id: 'loc', name: 'Paris' },
        currency: 'CHF',
      }),
    ).toMatchObject({ scope: 'location', location_id: 'loc', currency: 'CHF' })
  })

  it('loads a tariff being edited', () => {
    expect(tariffDefaults(tariff, { today: TODAY })).toEqual({
      scope: 'location',
      location_id: 'loc',
      currency: 'EUR',
      price_per_kwh: 0.2516,
      effective_from: '2026-01-01',
      notes: 'EDF',
    })
  })
})

describe('tariffIssues', () => {
  it('accepts a valid tariff, lower-case currency included', () => {
    expect(tariffIssues(valid({ currency: 'usd' }), false)).toEqual([])
    expect(tariffIssues(valid({ price_per_kwh: 0 }), false)).toEqual([])
  })

  it('requires a location for a location tariff (creation only)', () => {
    const v = valid({ scope: 'location', location_id: null })
    expect(paths(tariffIssues(v, false))).toEqual({
      location_id: 'energy:validation.locationRequired',
    })
    expect(tariffIssues(v, true)).toEqual([])
  })

  it('checks currency, price and date like the server', () => {
    expect(
      paths(
        tariffIssues(
          valid({ currency: 'EURO', price_per_kwh: 0.1234567, effective_from: '2026-02-30' }),
          false,
        ),
      ),
    ).toEqual({
      currency: 'energy:validation.currency',
      price_per_kwh: 'energy:validation.priceDecimals',
      effective_from: 'energy:validation.date',
    })
    expect(
      paths(
        tariffIssues(
          valid({ currency: '', price_per_kwh: 1001, effective_from: '1999-12-31' }),
          false,
        ),
      ),
    ).toEqual({
      currency: 'common:validation.required',
      price_per_kwh: 'common:validation.tooLarge',
      effective_from: 'energy:validation.dateTooOld',
    })
    expect(paths(tariffIssues(valid({ price_per_kwh: -1 }), false))).toEqual({
      price_per_kwh: 'common:validation.tooSmall',
    })
  })

  it('feeds the zod schema', () => {
    const result = buildTariffSchema(false).safeParse(valid({ price_per_kwh: null }))
    expect(result.success).toBe(false)
    expect(result.error?.issues[0]?.path).toEqual(['price_per_kwh'])
  })
})

describe('requests', () => {
  it('normalises the create body and drops the location of a default tariff', () => {
    expect(
      toCreateTariffRequest(
        valid({ currency: ' chf ', location_id: 'stale', notes: ' n ', price_per_kwh: 0.31 }),
      ),
    ).toEqual({
      location_id: null,
      currency: 'CHF',
      price_per_kwh: 0.31,
      effective_from: TODAY,
      notes: 'n',
    })
    expect(
      toCreateTariffRequest(valid({ scope: 'location', location_id: 'loc' })).location_id,
    ).toBe('loc')
  })

  it('never sends the location on update', () => {
    const body = toUpdateTariffRequest(tariffDefaults(tariff, { today: TODAY }))
    expect(body).toEqual({
      currency: 'EUR',
      price_per_kwh: 0.2516,
      effective_from: '2026-01-01',
      notes: 'EDF',
    })
    expect('location_id' in body).toBe(false)
  })
})
