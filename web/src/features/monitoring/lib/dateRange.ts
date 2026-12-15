/**
 * Day-granular date range filters (status events, DDoS events). The URL
 * keeps plain local days ("2026-12-15", the value of <input type="date">);
 * the API receives RFC 3339 instants at the start / end of those days.
 */

/** Inclusive range of local days; either side may be open. */
export interface DayRange {
  from: string | null
  to: string | null
}

const DAY_RE = /^(\d{4})-(\d{2})-(\d{2})$/

function parts(day: string): [number, number, number] | null {
  const match = DAY_RE.exec(day)
  if (!match) return null
  const y = Number(match[1])
  const m = Number(match[2])
  const d = Number(match[3])
  const date = new Date(y, m - 1, d)
  // Rejects 2026-02-31 and friends (Date silently rolls them over).
  if (date.getFullYear() !== y || date.getMonth() !== m - 1 || date.getDate() !== d) return null
  return [y, m, d]
}

/** True for a valid "YYYY-MM-DD" calendar day. */
export function isDay(value: string | null | undefined): value is string {
  return typeof value === 'string' && parts(value) !== null
}

/** Local day of an instant, as "YYYY-MM-DD". */
export function toDay(epochMs: number): string {
  const date = new Date(epochMs)
  const y = String(date.getFullYear()).padStart(4, '0')
  const m = String(date.getMonth() + 1).padStart(2, '0')
  const d = String(date.getDate()).padStart(2, '0')
  return `${y}-${m}-${d}`
}

/** The local day `days` days before `now` (0 = today). */
export function daysAgo(days: number, now: number): string {
  const date = new Date(now)
  date.setDate(date.getDate() - days)
  return toDay(date.getTime())
}

/** RFC 3339 instant at the local start (00:00:00.000) or end (23:59:59.999) of a day. */
export function dayToTimestamp(day: string, edge: 'start' | 'end'): string | undefined {
  const p = parts(day)
  if (!p) return undefined
  const [y, m, d] = p
  const date =
    edge === 'start' ? new Date(y, m - 1, d, 0, 0, 0, 0) : new Date(y, m - 1, d, 23, 59, 59, 999)
  return date.toISOString()
}

/** Reads a range from URL values, dropping invalid days and swapping reversed bounds. */
export function parseDayRange(from: string | null | undefined, to: string | null | undefined) {
  const a = isDay(from) ? from : null
  const b = isDay(to) ? to : null
  if (a && b && a > b) return { from: b, to: a } satisfies DayRange
  return { from: a, to: b } satisfies DayRange
}

/** API parameters (`from`, `to`) of a day range. */
export function dayRangeParams(range: DayRange): { from?: string; to?: string } {
  return {
    from: range.from ? dayToTimestamp(range.from, 'start') : undefined,
    to: range.to ? dayToTimestamp(range.to, 'end') : undefined,
  }
}
