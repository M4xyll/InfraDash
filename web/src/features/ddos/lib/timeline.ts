import type { DDoSSummary } from '@/api/types'

/** One day of the 30-day attack timeline. */
export interface TimelineDay {
  /** "YYYY-MM-DD" (UTC, as returned by the server). */
  day: string
  attacks: number
  /** Highest peak of the day (bps), null when unknown or no attack. */
  peak_bps: number | null
}

export const TIMELINE_DAYS = 30

const DAY_MS = 86_400_000

function utcDay(epochMs: number): string {
  return new Date(epochMs).toISOString().slice(0, 10)
}

/**
 * Exactly `days` consecutive days ending at the last day of the series (or
 * at `today`): days the server omits become zero-attack days so bars keep
 * a constant width and position.
 */
export function fillTimeline(
  timeline: DDoSSummary['timeline'],
  today: number,
  days = TIMELINE_DAYS,
): TimelineDay[] {
  const byDay = new Map<string, TimelineDay>()
  for (const entry of timeline) {
    if (!/^\d{4}-\d{2}-\d{2}$/.test(entry.day)) continue
    byDay.set(entry.day, {
      day: entry.day,
      attacks: Math.max(0, entry.attacks),
      peak_bps: entry.peak_bps,
    })
  }
  const last = [...byDay.keys()].sort().pop()
  const lastMs = last
    ? Math.max(Date.parse(`${last}T00:00:00Z`), Date.parse(`${utcDay(today)}T00:00:00Z`))
    : Date.parse(`${utcDay(today)}T00:00:00Z`)
  const result: TimelineDay[] = []
  for (let i = days - 1; i >= 0; i--) {
    const day = utcDay(lastMs - i * DAY_MS)
    result.push(byDay.get(day) ?? { day, attacks: 0, peak_bps: null })
  }
  return result
}

/** Totals of a timeline: attacks, days with attacks, highest peak. */
export function timelineTotals(days: readonly TimelineDay[]) {
  let attacks = 0
  let activeDays = 0
  let peak: number | null = null
  for (const d of days) {
    attacks += d.attacks
    if (d.attacks > 0) activeDays++
    if (d.peak_bps !== null && (peak === null || d.peak_bps > peak)) peak = d.peak_bps
  }
  return { attacks, activeDays, peak }
}
