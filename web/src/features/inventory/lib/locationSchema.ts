import type { CreateLocationRequest, Location, UpdateLocationRequest } from '@/api/types'
import { zs } from '@/components/forms/schemas'
import { z } from '@/lib/zod'

/**
 * Location create/edit form (docs/api.md §3). `country_code` is an
 * ISO 3166-1 alpha-2 code, upper-cased (the schema's CHECK constraint).
 */
export const locationFormSchema = z.object({
  name: zs.requiredString(128),
  kind: z.enum(['datacenter', 'homelab', 'office', 'cloud', 'colocation', 'other']),
  provider: zs.optionalString(128),
  address: zs.optionalString(512),
  city: zs.optionalString(128),
  country_code: z
    .string()
    .trim()
    .transform((v) => v.toUpperCase())
    .refine((v) => v === '' || /^[A-Z]{2}$/.test(v), 'inventory:validation.countryCode'),
  notes: zs.optionalString(4000),
})

export type LocationFormInput = z.input<typeof locationFormSchema>
export type LocationFormValues = z.output<typeof locationFormSchema>

/** Blank location form. */
export function emptyLocationForm(): LocationFormInput {
  return {
    name: '',
    kind: 'datacenter',
    provider: '',
    address: '',
    city: '',
    country_code: '',
    notes: '',
  }
}

/** Form values of an existing location. */
export function locationToForm(location: Location): LocationFormInput {
  return {
    name: location.name,
    kind: location.kind,
    provider: location.provider,
    address: location.address,
    city: location.city,
    country_code: location.country_code,
    notes: location.notes,
  }
}

/** POST /locations body (the form already holds the full shape). */
export function toLocationRequest(v: LocationFormValues): CreateLocationRequest {
  return { ...v }
}

/** PATCH /locations/{id} body: only changed fields. */
export function toLocationPatch(
  v: LocationFormValues,
  initial: LocationFormValues,
): UpdateLocationRequest {
  const patch: UpdateLocationRequest = {}
  for (const key of Object.keys(v) as (keyof LocationFormValues)[]) {
    if (v[key] !== initial[key]) Object.assign(patch, { [key]: v[key] })
  }
  return patch
}
