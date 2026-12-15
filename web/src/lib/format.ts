import { formatDistanceStrict, format as formatDateFns, isValid, parseISO } from 'date-fns'
import { enGB } from 'date-fns/locale/en-GB'
import { fr } from 'date-fns/locale/fr'
import type { Locale as DateFnsLocale } from 'date-fns'

/**
 * Display formatters. All functions accept null/undefined and return
 * EMPTY_VALUE ("—") for missing data so call sites never branch.
 * The active locale follows i18next (see i18n/index.ts → setFormatLocale).
 */

export const EMPTY_VALUE = '—'

export type FormatLocale = 'en' | 'fr'

let currentLocale: FormatLocale = 'en'

const intlLocales: Record<FormatLocale, string> = { en: 'en-US', fr: 'fr-FR' }
const dateLocales: Record<FormatLocale, DateFnsLocale> = { en: enGB, fr }

/** Sets the locale used by every formatter (called on language change). */
export function setFormatLocale(locale: string): void {
  currentLocale = locale.startsWith('fr') ? 'fr' : 'en'
}

/** Current formatter locale. */
export function getFormatLocale(): FormatLocale {
  return currentLocale
}

/** date-fns locale object for the current (or given) locale. */
export function getDateFnsLocale(locale: FormatLocale = currentLocale): DateFnsLocale {
  return dateLocales[locale]
}

type Num = number | null | undefined

function isNum(value: Num): value is number {
  return typeof value === 'number' && Number.isFinite(value)
}

const numberFormatCache = new Map<string, Intl.NumberFormat>()

function nf(locale: FormatLocale, options: Intl.NumberFormatOptions): Intl.NumberFormat {
  const key = `${locale}|${JSON.stringify(options)}`
  let fmt = numberFormatCache.get(key)
  if (!fmt) {
    fmt = new Intl.NumberFormat(intlLocales[locale], options)
    numberFormatCache.set(key, fmt)
  }
  return fmt
}

export interface NumberOptions {
  /** Maximum fraction digits (default 0). */
  decimals?: number
  /** Compact notation: 1.2K, 3.4M. */
  compact?: boolean
  locale?: FormatLocale
}

/** 12,345 / 12 345 (fr); compact: 12.3K. */
export function formatNumber(value: Num, options: NumberOptions = {}): string {
  if (!isNum(value)) return EMPTY_VALUE
  const { decimals = 0, compact = false, locale = currentLocale } = options
  return nf(locale, {
    maximumFractionDigits: compact ? Math.max(decimals, 1) : decimals,
    notation: compact ? 'compact' : 'standard',
  }).format(value)
}

const IEC_UNITS = ['B', 'KiB', 'MiB', 'GiB', 'TiB', 'PiB', 'EiB'] as const

export interface UnitParts {
  value: string
  unit: string
}

/** Splits bytes into a localized number and an IEC unit (for styled display). */
export function bytesParts(
  bytes: Num,
  options: Omit<NumberOptions, 'compact'> = {},
): UnitParts | null {
  if (!isNum(bytes)) return null
  const { decimals = 1, locale = currentLocale } = options
  const sign = bytes < 0 ? -1 : 1
  let abs = Math.abs(bytes)
  let unit = 0
  while (abs >= 1024 && unit < IEC_UNITS.length - 1) {
    abs /= 1024
    unit++
  }
  const digits = unit === 0 ? 0 : decimals
  return {
    value: nf(locale, { maximumFractionDigits: digits, minimumFractionDigits: 0 }).format(
      sign * abs,
    ),
    unit: IEC_UNITS[unit] ?? 'B',
  }
}

/** Bytes with IEC units (1 KiB = 1024 B): "1.5 GiB". */
export function formatBytes(bytes: Num, options: Omit<NumberOptions, 'compact'> = {}): string {
  const parts = bytesParts(bytes, options)
  return parts ? `${parts.value}\u00a0${parts.unit}` : EMPTY_VALUE
}

const BITRATE_UNITS = ['bps', 'Kbps', 'Mbps', 'Gbps', 'Tbps', 'Pbps'] as const

/** Splits a bit rate into a localized number and a decimal unit. */
export function bitrateParts(
  bps: Num,
  options: Omit<NumberOptions, 'compact'> = {},
): UnitParts | null {
  if (!isNum(bps)) return null
  const { decimals = 1, locale = currentLocale } = options
  const sign = bps < 0 ? -1 : 1
  let abs = Math.abs(bps)
  let unit = 0
  while (abs >= 1000 && unit < BITRATE_UNITS.length - 1) {
    abs /= 1000
    unit++
  }
  const digits = unit === 0 ? 0 : decimals
  return {
    value: nf(locale, { maximumFractionDigits: digits, minimumFractionDigits: 0 }).format(
      sign * abs,
    ),
    unit: BITRATE_UNITS[unit] ?? 'bps',
  }
}

/** Bits per second with decimal units (1 Kbps = 1000 bps): "940 Mbps". */
export function formatBitrate(bps: Num, options: Omit<NumberOptions, 'compact'> = {}): string {
  const parts = bitrateParts(bps, options)
  return parts ? `${parts.value}\u00a0${parts.unit}` : EMPTY_VALUE
}

/** Capacity entered in Mbps: 1000 → "1 Gbps". */
export function formatMbps(mbps: Num, options: Omit<NumberOptions, 'compact'> = {}): string {
  return isNum(mbps) ? formatBitrate(mbps * 1_000_000, options) : EMPTY_VALUE
}

/** Percent from a 0..100 value: 42.5 → "42.5%" ("42,5 %" in French). */
export function formatPercent(value: Num, options: Omit<NumberOptions, 'compact'> = {}): string {
  if (!isNum(value)) return EMPTY_VALUE
  const { decimals = 1, locale = currentLocale } = options
  return nf(locale, { style: 'percent', maximumFractionDigits: decimals }).format(value / 100)
}

const DURATION_UNITS: Record<
  FormatLocale,
  { d: string; h: string; m: string; s: string; sep: string }
> = {
  en: { d: 'd', h: 'h', m: 'm', s: 's', sep: '' },
  fr: { d: 'j', h: 'h', m: 'min', s: 's', sep: ' ' },
}

export interface DurationOptions {
  /** Number of units to show (default 2): "3d 4h", "4h 12m". */
  parts?: number
  locale?: FormatLocale
}

/** Compact duration from seconds: 273600 → "3d 4h" ("3 j 4 h" in French). */
export function formatDuration(seconds: Num, options: DurationOptions = {}): string {
  if (!isNum(seconds)) return EMPTY_VALUE
  const { parts = 2, locale = currentLocale } = options
  const u = DURATION_UNITS[locale]
  let rest = Math.max(0, Math.floor(seconds))
  const values: [number, string][] = [
    [Math.floor(rest / 86_400), u.d],
    [Math.floor((rest %= 86_400) / 3_600), u.h],
    [Math.floor((rest %= 3_600) / 60), u.m],
    [rest % 60, u.s],
  ]
  const firstNonZero = values.findIndex(([v]) => v > 0)
  if (firstNonZero === -1) return `0${u.sep}${u.s}`
  return values
    .slice(firstNonZero, firstNonZero + parts)
    .filter(([v]) => v > 0)
    .map(([v, unit]) => `${v}${u.sep}${unit}`)
    .join(' ')
}

type DateInput = string | number | Date | null | undefined

/** Parses an API timestamp (RFC 3339), epoch ms or Date; null when invalid. */
export function toDate(value: DateInput): Date | null {
  if (value === null || value === undefined || value === '') return null
  const date = typeof value === 'string' ? parseISO(value) : new Date(value)
  return isValid(date) ? date : null
}

/** "15 Dec 2026" / "15 déc. 2026". */
export function formatDate(value: DateInput, locale: FormatLocale = currentLocale): string {
  const date = toDate(value)
  return date ? formatDateFns(date, 'PP', { locale: dateLocales[locale] }) : EMPTY_VALUE
}

/** "15 Dec 2026, 14:03" (24-hour clock in both locales). */
export function formatDateTime(value: DateInput, locale: FormatLocale = currentLocale): string {
  const date = toDate(value)
  return date ? formatDateFns(date, 'PP, HH:mm', { locale: dateLocales[locale] }) : EMPTY_VALUE
}

/** "14:03:27". */
export function formatTime(value: DateInput, locale: FormatLocale = currentLocale): string {
  const date = toDate(value)
  return date ? formatDateFns(date, 'HH:mm:ss', { locale: dateLocales[locale] }) : EMPTY_VALUE
}

/** Below this distance a timestamp reads "just now" instead of a seconds count. */
const JUST_NOW_MS = 45_000
const justNow: Record<FormatLocale, string> = { en: 'just now', fr: "à l'instant" }

/**
 * "3 minutes ago" / "il y a 3 minutes"; anything within 45 s (including small
 * clock skew into the future) reads "just now". `now` is injectable for tests.
 */
export function formatRelative(
  value: DateInput,
  options: { now?: Date; locale?: FormatLocale } = {},
): string {
  const date = toDate(value)
  if (!date) return EMPTY_VALUE
  const localeKey = options.locale ?? currentLocale
  const now = options.now ?? new Date()
  if (Math.abs(now.getTime() - date.getTime()) < JUST_NOW_MS) return justNow[localeKey]
  return formatDistanceStrict(date, now, { addSuffix: true, locale: dateLocales[localeKey] })
}
