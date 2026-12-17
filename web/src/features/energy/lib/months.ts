/**
 * UTC calendar helpers. Energy months and days are UTC (docs/api.md §11):
 * a browser in another time zone must not shift "today" or the month.
 */

const MONTH_RE = /^(\d{4})-(0[1-9]|1[0-2])$/
const DAY_RE = /^\d{4}-\d{2}-\d{2}$/

/** "2026-12" for an epoch time. */
export function utcMonthOf(epochMs: number): string {
  return new Date(epochMs).toISOString().slice(0, 7)
}

/** "2026-12-17" for an epoch time. */
export function utcDayOf(epochMs: number): string {
  return new Date(epochMs).toISOString().slice(0, 10)
}

/** True for a "YYYY-MM" month. */
export function isMonth(value: string | null | undefined): value is string {
  return MONTH_RE.test(value ?? '')
}

/** True for a "YYYY-MM-DD" string that is a real calendar date. */
export function isDay(value: string | null | undefined): value is string {
  if (!value || !DAY_RE.test(value)) return false
  const ms = Date.parse(`${value}T00:00:00Z`)
  return Number.isFinite(ms) && utcDayOf(ms) === value
}

/** The month `delta` months after `month` ("2026-12", 1 → "2027-01"). */
export function shiftMonth(month: string, delta: number): string {
  const match = MONTH_RE.exec(month)
  if (!match) return month
  const index = Number(match[1]) * 12 + (Number(match[2]) - 1) + delta
  const year = Math.floor(index / 12)
  const m = index - year * 12 + 1
  return `${String(year).padStart(4, '0')}-${String(m).padStart(2, '0')}`
}

/** The day before `day` ("2026-07-01" → "2026-06-30"); used for exclusive ends. */
export function previousDay(day: string): string {
  const ms = Date.parse(`${day}T00:00:00Z`)
  return Number.isFinite(ms) ? utcDayOf(ms - 86_400_000) : day
}

/**
 * A date-only string as a local Date at noon, for display: formatting the
 * UTC midnight in a negative-offset zone would show the previous day.
 */
export function dayAsLocalDate(day: string): Date {
  const [y = 1970, m = 1, d = 1] = day.split('-').map(Number)
  return new Date(y, m - 1, d, 12)
}

/** First day of `month` as a local noon Date (month labels). */
export function monthAsLocalDate(month: string): Date {
  return dayAsLocalDate(`${month}-01`)
}
