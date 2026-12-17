import { describe, expect, it } from 'vitest'

import type { EnergyTariff } from '@/api/types'

import {
  COMMON_CURRENCIES,
  currencySuggestions,
  formatMoney,
  formatMoneyList,
  formatPrice,
  formatSmallMoney,
  isCurrencyCode,
  normalizeCurrency,
  suggestedCurrency,
} from './money'

/** ICU uses (narrow) no-break spaces in French; compare with plain spaces. */
const plain = (s: string) => s.replace(/\s/g, ' ')

function tariff(currency: string, created_at: string): EnergyTariff {
  return {
    id: `${currency}-${created_at}`,
    location: null,
    currency,
    price_per_kwh: 0.2,
    effective_from: '2026-01-01',
    effective_to: null,
    current: true,
    notes: '',
    created_at,
    updated_at: created_at,
  }
}

describe('formatMoney', () => {
  it('formats with the currency of the amount', () => {
    expect(formatMoney(12.4, 'EUR', { locale: 'en' })).toBe('€12.40')
    expect(plain(formatMoney(12.4, 'EUR', { locale: 'fr' }))).toBe('12,40 €')
    expect(formatMoney(1234, 'JPY', { locale: 'en' })).toBe('¥1,234')
    expect(formatMoney(null, 'EUR')).toBe('—')
    expect(formatMoney(Number.POSITIVE_INFINITY, 'EUR')).toBe('—')
  })

  it('accepts lower-case codes and falls back for malformed ones', () => {
    expect(formatMoney(3, 'usd', { locale: 'en' })).toBe('$3.00')
    expect(plain(formatMoney(3, 'EURO', { locale: 'en' }))).toBe('3.00 EURO')
    expect(formatMoney(3, '', { locale: 'en' })).toBe('3.00')
  })

  it('never asks for fewer maximum than minimum digits', () => {
    expect(formatMoney(5, 'JPY', { maxDecimals: 4, locale: 'en' })).toBe('¥5')
    expect(formatMoney(0.12345, 'EUR', { maxDecimals: 4, locale: 'en' })).toBe('€0.1235')
    expect(formatMoney(0.5, 'EUR', { maxDecimals: 0, locale: 'en' })).toMatch(/^€[01]$/)
  })
})

describe('small amounts and prices', () => {
  it('keeps four decimals under 10', () => {
    expect(formatSmallMoney(0.0412, 'EUR', 'en')).toBe('€0.0412')
    expect(formatSmallMoney(0, 'EUR', 'en')).toBe('€0.00')
    expect(formatSmallMoney(12.3456, 'EUR', 'en')).toBe('€12.35')
  })

  it('shows up to six decimals for a price per kWh', () => {
    expect(formatPrice(0.251634, 'EUR', 'en')).toBe('€0.251634')
    expect(formatPrice(0.25, 'EUR', 'en')).toBe('€0.25')
  })

  it('lists currencies side by side', () => {
    expect(
      formatMoneyList(
        [
          { currency: 'EUR', amount: 12.4 },
          { currency: 'USD', amount: 3.1 },
        ],
        (m) => formatMoney(m.amount, m.currency, { locale: 'en' }),
      ),
    ).toBe('€12.40 · $3.10')
    expect(formatMoneyList([])).toBe('—')
  })
})

describe('currency codes', () => {
  it('normalises and validates ISO codes', () => {
    expect(normalizeCurrency(' eur ')).toBe('EUR')
    expect(isCurrencyCode('chf')).toBe(true)
    expect(isCurrencyCode('EU')).toBe(false)
    expect(isCurrencyCode('E1R')).toBe(false)
  })

  it('suggests the currency most tariffs use, newest on ties', () => {
    expect(suggestedCurrency([])).toBe('')
    expect(
      suggestedCurrency([
        tariff('EUR', '2026-01-01T00:00:00Z'),
        tariff('USD', '2026-02-01T00:00:00Z'),
        tariff('EUR', '2026-01-02T00:00:00Z'),
      ]),
    ).toBe('EUR')
    expect(
      suggestedCurrency([
        tariff('EUR', '2026-01-01T00:00:00Z'),
        tariff('USD', '2026-02-01T00:00:00Z'),
      ]),
    ).toBe('USD')
  })

  it('lists used currencies first, then the common ones once', () => {
    const list = currencySuggestions([
      tariff('USD', '2026-01-01T00:00:00Z'),
      tariff('XOF', '2026-01-01T00:00:00Z'),
    ])
    expect(list.slice(0, 3)).toEqual(['USD', 'XOF', 'EUR'])
    expect(list.filter((c) => c === 'USD')).toHaveLength(1)
    expect(list).toHaveLength(COMMON_CURRENCIES.length + 1)
  })
})
