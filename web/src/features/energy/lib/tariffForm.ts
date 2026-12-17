import type { EnergyTariff, EnergyTariffInput } from '@/api/types'
import { z } from '@/lib/zod'

import { isCurrencyCode, normalizeCurrency } from './money'
import { isDay } from './months'
import type { FormIssue } from './sourceForm'

/** Server limits (internal/server/modules/energy/validate_tariff.go). */
export const TARIFF_LIMITS = {
  maxPrice: 1000,
  decimals: 6,
  minDate: '2000-01-01',
  notes: 4096,
} as const

export type TariffScope = 'default' | 'location'

export interface TariffFormValues {
  /** Creation only: the location is fixed afterwards. */
  scope: TariffScope
  location_id: string | null
  currency: string
  price_per_kwh: number | null
  effective_from: string
  notes: string
}

/** True when `price` has at most 6 decimals, compared as the server does. */
export function hasAtMostSixDecimals(price: number): boolean {
  const p = 10 ** TARIFF_LIMITS.decimals
  return Math.round(price * p) / p === price
}

export interface TariffPreset {
  /** Location the new tariff is for (null = default tariff). */
  location?: { id: string; name: string } | null
  currency?: string
  /** "YYYY-MM-DD" (UTC). */
  today: string
}

/** Form values for a new tariff (`preset`), or for editing `tariff`. */
export function tariffDefaults(
  tariff: EnergyTariff | null,
  preset: TariffPreset,
): TariffFormValues {
  if (tariff) {
    return {
      scope: tariff.location ? 'location' : 'default',
      location_id: tariff.location?.id ?? null,
      currency: tariff.currency,
      price_per_kwh: tariff.price_per_kwh,
      effective_from: tariff.effective_from,
      notes: tariff.notes,
    }
  }
  return {
    scope: preset.location ? 'location' : 'default',
    location_id: preset.location?.id ?? null,
    currency: preset.currency ?? '',
    price_per_kwh: null,
    effective_from: preset.today,
    notes: '',
  }
}

/** Validation of the tariff form (`editing`: the scope is not editable). */
export function tariffIssues(values: TariffFormValues, editing: boolean): FormIssue[] {
  const issues: FormIssue[] = []
  const add = (path: FormIssue['path'], message: string | null) => {
    if (message) issues.push({ path, message })
  }
  if (!editing && values.scope === 'location' && !values.location_id)
    add(['location_id'], 'energy:validation.locationRequired')

  if (values.currency.trim() === '') add(['currency'], 'common:validation.required')
  else if (!isCurrencyCode(values.currency)) add(['currency'], 'energy:validation.currency')

  const price = values.price_per_kwh
  if (price === null) add(['price_per_kwh'], 'common:validation.required')
  else if (Number.isNaN(price)) add(['price_per_kwh'], 'common:validation.number')
  else if (price < 0) add(['price_per_kwh'], 'common:validation.tooSmall')
  else if (price > TARIFF_LIMITS.maxPrice) add(['price_per_kwh'], 'common:validation.tooLarge')
  else if (!hasAtMostSixDecimals(price)) add(['price_per_kwh'], 'energy:validation.priceDecimals')

  const from = values.effective_from.trim()
  if (from === '') add(['effective_from'], 'common:validation.required')
  else if (!isDay(from)) add(['effective_from'], 'energy:validation.date')
  else if (from < TARIFF_LIMITS.minDate) add(['effective_from'], 'energy:validation.dateTooOld')

  if (values.notes.trim().length > TARIFF_LIMITS.notes) add(['notes'], 'common:validation.tooLong')
  return issues
}

const looseNumber = z.custom<number | null>((v) => v === null || typeof v === 'number')

/** zod schema of the tariff sheet (shape only; the rules come from `tariffIssues`). */
export function buildTariffSchema(editing: boolean) {
  return z
    .object({
      scope: z.enum(['default', 'location']),
      location_id: z.string().nullable(),
      currency: z.string(),
      price_per_kwh: looseNumber,
      effective_from: z.string(),
      notes: z.string(),
    })
    .superRefine((values, ctx) => {
      for (const issue of tariffIssues(values, editing)) {
        ctx.addIssue({ code: 'custom', path: issue.path, message: issue.message })
      }
    })
}

/** `POST /energy/tariffs` body. */
export function toCreateTariffRequest(values: TariffFormValues): EnergyTariffInput {
  return {
    location_id: values.scope === 'location' ? values.location_id : null,
    currency: normalizeCurrency(values.currency),
    price_per_kwh: values.price_per_kwh ?? 0,
    effective_from: values.effective_from.trim(),
    notes: values.notes.trim(),
  }
}

/** `PATCH /energy/tariffs/{id}` body (`location_id` is fixed at creation). */
export function toUpdateTariffRequest(values: TariffFormValues): EnergyTariffInput {
  const { location_id: _fixed, ...body } = toCreateTariffRequest(values)
  return body
}
