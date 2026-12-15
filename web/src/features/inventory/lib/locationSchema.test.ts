import { describe, expect, it } from 'vitest'

import {
  emptyLocationForm,
  locationFormSchema,
  locationToForm,
  toLocationPatch,
} from './locationSchema'

describe('locationFormSchema', () => {
  it('requires a name and upper-cases the country code', () => {
    const v = locationFormSchema.parse({
      ...emptyLocationForm(),
      name: 'Paris',
      country_code: ' fr ',
    })
    expect(v.country_code).toBe('FR')
    expect(locationFormSchema.safeParse(emptyLocationForm()).success).toBe(false)
  })

  it('rejects codes that are not two letters', () => {
    for (const code of ['FRA', 'F1', 'f']) {
      const r = locationFormSchema.safeParse({
        ...emptyLocationForm(),
        name: 'X',
        country_code: code,
      })
      expect(r.success, code).toBe(false)
    }
    const empty = locationFormSchema.safeParse({ ...emptyLocationForm(), name: 'X' })
    expect(empty.success).toBe(true)
  })
})

describe('toLocationPatch', () => {
  it('sends only the changed fields', () => {
    const initial = locationFormSchema.parse(
      locationToForm({
        id: 'l',
        name: 'Paris',
        kind: 'datacenter',
        provider: 'Equinix',
        address: '',
        city: 'Paris',
        country_code: 'FR',
        notes: '',
        asset_count: 3,
        created_at: '',
        updated_at: '',
      }),
    )
    expect(toLocationPatch({ ...initial, city: 'Saint-Denis' }, initial)).toEqual({
      city: 'Saint-Denis',
    })
    expect(toLocationPatch(initial, initial)).toEqual({})
  })
})
