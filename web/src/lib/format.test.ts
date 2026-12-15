import { afterEach, describe, expect, it } from 'vitest'

import {
  EMPTY_VALUE,
  formatBitrate,
  formatBytes,
  formatDateTime,
  formatDuration,
  formatMbps,
  formatNumber,
  formatPercent,
  formatRelative,
  setFormatLocale,
  toDate,
} from './format'

/** Normalises the no-break spaces Intl and the formatters insert. */
const plain = (s: string) => s.replace(/[\u00a0\u202f]/g, ' ')

afterEach(() => setFormatLocale('en'))

describe('formatNumber', () => {
  it('formats per locale', () => {
    expect(formatNumber(12345.678, { locale: 'en' })).toBe('12,346')
    expect(plain(formatNumber(12345.678, { locale: 'fr', decimals: 1 }))).toBe('12 345,7')
    expect(formatNumber(1520, { locale: 'en', compact: true })).toBe('1.5K')
  })

  it('returns the placeholder for missing values', () => {
    expect(formatNumber(null)).toBe(EMPTY_VALUE)
    expect(formatNumber(Number.NaN)).toBe(EMPTY_VALUE)
    expect(formatNumber(Infinity)).toBe(EMPTY_VALUE)
  })
})

describe('formatBytes', () => {
  it('uses IEC units', () => {
    expect(plain(formatBytes(0, { locale: 'en' }))).toBe('0 B')
    expect(plain(formatBytes(1023, { locale: 'en' }))).toBe('1,023 B')
    expect(plain(formatBytes(1536, { locale: 'en' }))).toBe('1.5 KiB')
    expect(plain(formatBytes(5 * 1024 ** 4, { locale: 'en' }))).toBe('5 TiB')
    expect(plain(formatBytes(1.25 * 1024 ** 3, { locale: 'fr', decimals: 2 }))).toBe('1,25 GiB')
  })

  it('keeps value and unit together with a no-break space', () => {
    expect(formatBytes(2048, { locale: 'en' })).toBe('2 KiB')
  })

  it('handles negatives and missing values', () => {
    expect(plain(formatBytes(-2048, { locale: 'en' }))).toBe('-2 KiB')
    expect(formatBytes(undefined)).toBe(EMPTY_VALUE)
  })
})

describe('formatBitrate and formatMbps', () => {
  it('uses decimal units', () => {
    expect(plain(formatBitrate(940_000_000, { locale: 'en' }))).toBe('940 Mbps')
    expect(plain(formatBitrate(1_250_000_000, { locale: 'en' }))).toBe('1.3 Gbps')
    expect(plain(formatBitrate(999, { locale: 'en' }))).toBe('999 bps')
    expect(plain(formatMbps(1000, { locale: 'en' }))).toBe('1 Gbps')
    expect(formatMbps(null)).toBe(EMPTY_VALUE)
  })
})

describe('formatPercent', () => {
  it('takes 0..100 values', () => {
    expect(formatPercent(42.5, { locale: 'en' })).toBe('42.5%')
    expect(plain(formatPercent(42.5, { locale: 'fr' }))).toBe('42,5 %')
    expect(formatPercent(100, { locale: 'en', decimals: 0 })).toBe('100%')
    expect(formatPercent(undefined)).toBe(EMPTY_VALUE)
  })
})

describe('formatDuration', () => {
  it('shows the two largest units', () => {
    expect(formatDuration(273_600, { locale: 'en' })).toBe('3d 4h')
    expect(plain(formatDuration(273_600, { locale: 'fr' }))).toBe('3 j 4 h')
    expect(formatDuration(4 * 3600 + 12 * 60 + 5, { locale: 'en' })).toBe('4h 12m')
    expect(formatDuration(59, { locale: 'en' })).toBe('59s')
    expect(formatDuration(0, { locale: 'en' })).toBe('0s')
    expect(formatDuration(86_400 + 30, { locale: 'en' })).toBe('1d')
  })
})

describe('dates', () => {
  it('parses API timestamps and rejects garbage', () => {
    expect(toDate('2026-12-15T10:00:00Z')?.toISOString()).toBe('2026-12-15T10:00:00.000Z')
    expect(toDate('not a date')).toBeNull()
    expect(toDate(null)).toBeNull()
  })

  it('formats date-times in both locales', () => {
    const local = new Date(2026, 11, 15, 14, 3)
    expect(formatDateTime(local, 'en')).toBe('15 Dec 2026, 14:03')
    expect(formatDateTime(local, 'fr')).toBe('15 déc. 2026, 14:03')
    expect(formatDateTime(null)).toBe(EMPTY_VALUE)
  })

  it('formats relative times', () => {
    const now = new Date('2026-12-15T12:00:00Z')
    expect(formatRelative('2026-12-15T11:57:00Z', { now, locale: 'en' })).toBe('3 minutes ago')
    expect(formatRelative('2026-12-15T11:57:00Z', { now, locale: 'fr' })).toBe('il y a 3 minutes')
  })

  it('collapses the last 45 seconds and small future skew into "just now"', () => {
    const now = new Date('2026-12-15T12:00:00Z')
    expect(formatRelative('2026-12-15T11:59:30Z', { now, locale: 'en' })).toBe('just now')
    expect(formatRelative('2026-12-15T12:00:10Z', { now, locale: 'fr' })).toBe("à l'instant")
    expect(formatRelative('2026-12-15T11:59:00Z', { now, locale: 'en' })).toBe('1 minute ago')
  })

  it('follows the active locale', () => {
    setFormatLocale('fr-CA')
    expect(plain(formatNumber(1234.5, { decimals: 1 }))).toBe('1 234,5')
  })
})
