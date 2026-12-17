import type { EnergyDaily, Money } from '@/api/types'

/** One bar of the daily chart. */
export interface DailyPoint {
  /** "YYYY-MM-DD" (UTC). */
  day: string
  /** Day of the month, the x tick. */
  dom: number
  /** null for days that have not started yet: no bar, not a zero. */
  kwh: number | null
  costs: Money[]
}

/**
 * Bars of a month. The server lists every day with `kwh: 0` when there is no
 * data; days after `today` (UTC) become null so the current month does not
 * look like a sudden drop to zero.
 */
export function toDailyPoints(daily: EnergyDaily, today: string): DailyPoint[] {
  return daily.days.map((d) => ({
    day: d.day,
    dom: Number(d.day.slice(8, 10)),
    kwh: d.day > today ? null : d.kwh,
    costs: d.costs,
  }))
}

export interface DailyStats {
  /** Days with consumption. */
  activeDays: number
  /** Busiest day, null when nothing was recorded. */
  peak: DailyPoint | null
  /** Mean over the days with consumption, null when none. */
  averageKwh: number | null
}

/** Headline numbers of a month of bars. */
export function dailyStats(points: readonly DailyPoint[]): DailyStats {
  let activeDays = 0
  let total = 0
  let peak: DailyPoint | null = null
  for (const p of points) {
    if (p.kwh === null || p.kwh <= 0) continue
    activeDays++
    total += p.kwh
    if (peak === null || p.kwh > (peak.kwh ?? 0)) peak = p
  }
  return { activeDays, peak, averageKwh: activeDays > 0 ? total / activeDays : null }
}
