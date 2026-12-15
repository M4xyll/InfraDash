/**
 * Display helpers for address counts that may exceed Number's safe range
 * (IPv6 subnet sizes arrive as decimal strings, e.g. "18446744073709551616").
 * Never convert such strings with Number(): parse them as BigInt here.
 */
import { formatNumber, getFormatLocale, type FormatLocale } from '@/lib/format'

export type CountInput = bigint | number | string | null | undefined

const MAX_SAFE = BigInt(Number.MAX_SAFE_INTEGER)
const SUPERSCRIPT = ['⁰', '¹', '²', '³', '⁴', '⁵', '⁶', '⁷', '⁸', '⁹']

/** Parses a non-negative count; invalid input becomes null. */
export function toBigCount(value: CountInput): bigint | null {
  if (value === null || value === undefined) return null
  if (typeof value === 'bigint') return value < 0n ? null : value
  if (typeof value === 'number') {
    return Number.isFinite(value) && value >= 0 ? BigInt(Math.floor(value)) : null
  }
  const text = value.trim()
  return /^\d+$/.test(text) ? BigInt(text) : null
}

/** Superscript digits ("64" → "⁶⁴"). */
export function superscript(n: number): string {
  return String(n)
    .split('')
    .map((d) => SUPERSCRIPT[Number(d)] ?? d)
    .join('')
}

/** Number of bits needed to write `value` (0n → 0). */
export function bitLength(value: bigint): number {
  return value <= 0n ? 0 : value.toString(2).length
}

/** Exponent when `value` is an exact power of two, else null. */
export function powerOfTwo(value: bigint): number | null {
  if (value <= 0n) return null
  return (value & (value - 1n)) === 0n ? bitLength(value) - 1 : null
}

export interface CountFormat {
  /** Text to display. */
  text: string
  /** True when `text` is rounded (scientific or "≈ 2ⁿ"). */
  approximate: boolean
  /** Exact decimal digits, for a title/tooltip. */
  exact: string
}

/**
 * Formats a count for display:
 *   ≤ 2^53            → grouped digits ("65,536")
 *   exact power of 2  → "2⁶⁴"
 *   within 1 ppm of 2ⁿ → "≈ 2⁶⁴" (a /64 minus a few used addresses)
 *   otherwise         → 3 significant digits, "1.84 × 10¹⁹"
 */
export function formatCount(
  value: CountInput,
  locale: FormatLocale = getFormatLocale(),
): CountFormat {
  const n = toBigCount(value)
  if (n === null) return { text: formatNumber(null), approximate: false, exact: '' }
  const exact = n.toString()
  if (n <= MAX_SAFE) return { text: formatNumber(Number(n), { locale }), approximate: false, exact }

  const exponent = powerOfTwo(n)
  if (exponent !== null) return { text: `2${superscript(exponent)}`, approximate: false, exact }

  const upper = 1n << BigInt(bitLength(n))
  if ((upper - n) * 1_000_000n < upper) {
    return { text: `≈ 2${superscript(bitLength(n))}`, approximate: true, exact }
  }

  let digits = exact.length - 1
  let mantissa = Math.round(Number(exact.slice(0, 4)) / 10) / 100
  if (mantissa >= 10) {
    // 9.996 rounds up to 10.00: carry into the exponent.
    mantissa /= 10
    digits += 1
  }
  const formatted = formatNumber(mantissa, { decimals: 2, locale })
  return { text: `${formatted} × 10${superscript(digits)}`, approximate: true, exact }
}

/**
 * `part / whole × 100` computed with BigInt (6 significant decimals), safe
 * for 128-bit sizes. Returns 0 when `whole` is 0 or invalid.
 */
export function percentOf(part: CountInput, whole: CountInput): number {
  const p = toBigCount(part)
  const w = toBigCount(whole)
  if (p === null || w === null || w === 0n) return 0
  const scaled = (p * 100_000_000n) / w // percent × 10^6
  return Number(scaled) / 1_000_000
}

/** Sum of counts (numbers or decimal strings) as BigInt. */
export function sumCounts(...values: CountInput[]): bigint {
  return values.reduce<bigint>((acc, v) => acc + (toBigCount(v) ?? 0n), 0n)
}
