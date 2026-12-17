import { EMPTY_VALUE, formatNumber, type FormatLocale, type UnitParts } from '@/lib/format'

/**
 * Power and energy units. The API rounds watts to 0.1 W and energy to the
 * Wh (docs/api.md §11): the display keeps about three significant digits so
 * a 742 W server and a 48 kW room read at the same glance.
 */

type Num = number | null | undefined

function isNum(value: Num): value is number {
  return typeof value === 'number' && Number.isFinite(value)
}

/** Fraction digits for about three significant digits (at most `max`). */
function digitsFor(abs: number, max: number): number {
  if (abs === 0) return 0
  if (abs < 10) return Math.min(max, 2)
  if (abs < 100) return Math.min(max, 1)
  return 0
}

const POWER_UNITS = [
  { unit: 'W', factor: 1 },
  { unit: 'kW', factor: 1e3 },
  { unit: 'MW', factor: 1e6 },
] as const

const ENERGY_UNITS = [
  { unit: 'kWh', factor: 1 },
  { unit: 'MWh', factor: 1e3 },
  { unit: 'GWh', factor: 1e6 },
] as const

function scaled(
  value: number,
  units: readonly { unit: string; factor: number }[],
  locale: FormatLocale | undefined,
  smallDigits: (abs: number) => number,
): UnitParts {
  const abs = Math.abs(value)
  let pick = units[0] ?? { unit: '', factor: 1 }
  for (const u of units) if (abs >= u.factor) pick = u
  const v = value / pick.factor
  const decimals = pick.factor === 1 ? smallDigits(Math.abs(v)) : digitsFor(Math.abs(v), 2)
  return { value: formatNumber(v, { decimals, locale }), unit: pick.unit }
}

/** 742 W, 7.4 W, 1.24 kW, 48.3 kW. */
export function powerParts(watts: Num, locale?: FormatLocale): UnitParts | null {
  if (!isNum(watts)) return null
  // Below 10 W the 0.1 W resolution of the API is meaningful; above, whole watts.
  return scaled(watts, POWER_UNITS, locale, (abs) => (abs > 0 && abs < 10 ? 1 : 0))
}

/** "742 W" / "1.24 kW". */
export function formatPower(watts: Num, locale?: FormatLocale): string {
  const parts = powerParts(watts, locale)
  return parts ? `${parts.value}\u00a0${parts.unit}` : EMPTY_VALUE
}

/** 0.412 kWh, 5.27 kWh, 312 kWh, 1.25 MWh. */
export function energyParts(kwh: Num, locale?: FormatLocale): UnitParts | null {
  if (!isNum(kwh)) return null
  // Under 1 kWh the Wh resolution of the API is kept (0.412 kWh).
  return scaled(kwh, ENERGY_UNITS, locale, (abs) => (abs > 0 && abs < 1 ? 3 : digitsFor(abs, 2)))
}

/** "5.27 kWh" / "1.25 MWh". */
export function formatEnergy(kwh: Num, locale?: FormatLocale): string {
  const parts = energyParts(kwh, locale)
  return parts ? `${parts.value}\u00a0${parts.unit}` : EMPTY_VALUE
}
