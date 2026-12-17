import type { EnergyTariff, Money } from '@/api/types'
import { EMPTY_VALUE, getFormatLocale, type FormatLocale } from '@/lib/format'

/**
 * Money of the energy module. Amounts come in any ISO 4217 currency, one
 * entry per currency (docs/api.md §11): they are never converted or summed
 * across currencies, only listed side by side.
 */

const INTL_LOCALES: Record<FormatLocale, string> = { en: 'en-US', fr: 'fr-FR' }

const ISO_RE = /^[A-Z]{3}$/

/** Currencies offered as suggestions in the tariff form (any ISO code is accepted). */
export const COMMON_CURRENCIES = [
  'EUR',
  'USD',
  'GBP',
  'CHF',
  'CAD',
  'AUD',
  'JPY',
  'SEK',
  'NOK',
  'DKK',
  'PLN',
  'CZK',
] as const

const cache = new Map<string, Intl.NumberFormat>()

function currencyFormat(
  locale: FormatLocale,
  currency: string,
  maxDecimals: number | undefined,
): Intl.NumberFormat {
  const key = `${locale}|${currency}|${maxDecimals ?? ''}`
  let fmt = cache.get(key)
  if (!fmt) {
    const base: Intl.NumberFormatOptions = { style: 'currency', currency }
    if (maxDecimals !== undefined) {
      // The minimum must not exceed the maximum: JPY has 0 default digits, EUR 2.
      const defaults = new Intl.NumberFormat(INTL_LOCALES[locale], base).resolvedOptions()
      const min = Math.min(defaults.minimumFractionDigits ?? 0, maxDecimals)
      base.minimumFractionDigits = min
      base.maximumFractionDigits = Math.max(min, maxDecimals)
    }
    fmt = new Intl.NumberFormat(INTL_LOCALES[locale], base)
    cache.set(key, fmt)
  }
  return fmt
}

export interface MoneyOptions {
  /** Maximum fraction digits (default: the currency's own, e.g. 2 for EUR). */
  maxDecimals?: number
  locale?: FormatLocale
}

/** "€12.40" / "12,40 €"; a malformed code falls back to "12.40 XYZ". */
export function formatMoney(
  amount: number | null | undefined,
  currency: string,
  options: MoneyOptions = {},
): string {
  if (typeof amount !== 'number' || !Number.isFinite(amount)) return EMPTY_VALUE
  const locale = options.locale ?? getFormatLocale()
  const code = currency.trim().toUpperCase()
  if (ISO_RE.test(code)) {
    try {
      return currencyFormat(locale, code, options.maxDecimals).format(amount)
    } catch {
      // Unsupported code: plain rendering below.
    }
  }
  const digits = options.maxDecimals ?? 2
  const number = new Intl.NumberFormat(INTL_LOCALES[locale], {
    minimumFractionDigits: Math.min(2, digits),
    maximumFractionDigits: digits,
  }).format(amount)
  return code ? `${number}\u00a0${code}` : number
}

/**
 * Small amounts (cost per hour, a day of a single server) keep up to four
 * decimals, the precision of the API, so they do not all read "€0.00".
 */
export function formatSmallMoney(
  amount: number | null | undefined,
  currency: string,
  locale?: FormatLocale,
): string {
  const small = typeof amount === 'number' && amount !== 0 && Math.abs(amount) < 10
  return formatMoney(amount, currency, { maxDecimals: small ? 4 : undefined, locale })
}

/** Price per kWh: up to the 6 decimals a tariff may have ("€0.2516"). */
export function formatPrice(
  price: number | null | undefined,
  currency: string,
  locale?: FormatLocale,
): string {
  return formatMoney(price, currency, { maxDecimals: 6, locale })
}

/** "€12.40 · $3.10" (empty list → "—"). */
export function formatMoneyList(
  list: readonly Money[],
  format: (m: Money) => string = (m) => formatMoney(m.amount, m.currency),
): string {
  return list.length === 0 ? EMPTY_VALUE : list.map(format).join(' · ')
}

/** Normalised currency code as the server stores it ("eur " → "EUR"). */
export function normalizeCurrency(input: string): string {
  return input.trim().toUpperCase()
}

/** True for a three-letter ISO 4217-shaped code. */
export function isCurrencyCode(input: string): boolean {
  return ISO_RE.test(normalizeCurrency(input))
}

/**
 * Currency to propose for a new tariff: the one most tariffs already use
 * (ties → the most recently created), or "" when there are none.
 */
export function suggestedCurrency(tariffs: readonly EnergyTariff[]): string {
  const counts = new Map<string, { n: number; latest: string }>()
  for (const t of tariffs) {
    const c = counts.get(t.currency) ?? { n: 0, latest: '' }
    c.n++
    if (t.created_at > c.latest) c.latest = t.created_at
    counts.set(t.currency, c)
  }
  let best = ''
  let bestCount = { n: 0, latest: '' }
  for (const [currency, c] of counts) {
    if (c.n > bestCount.n || (c.n === bestCount.n && c.latest > bestCount.latest)) {
      best = currency
      bestCount = c
    }
  }
  return best
}

/** Currencies to suggest: those in use first, then the common ones. */
export function currencySuggestions(tariffs: readonly EnergyTariff[]): string[] {
  const used = [...new Set(tariffs.map((t) => t.currency))].sort()
  return [...used, ...COMMON_CURRENCIES.filter((c) => !used.includes(c))]
}
