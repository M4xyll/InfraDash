/** Server bounds of `report_interval_seconds` (CHECK 5..3600, default 10). */
export const REPORT_INTERVAL = { min: 5, max: 3600, default: 10 } as const

/**
 * Slider stops: fine-grained where it matters (live dashboards), coarse for
 * long intervals, so 5 s and 1 h are both a short drag away.
 */
export const INTERVAL_STOPS: readonly number[] = [
  5, 10, 15, 20, 30, 45, 60, 90, 120, 180, 300, 600, 900, 1800, 3600,
]

/** Index of the stop closest to `seconds` (ties go to the shorter interval). */
export function intervalToStop(seconds: number): number {
  let best = 0
  for (let i = 1; i < INTERVAL_STOPS.length; i++) {
    const stop = INTERVAL_STOPS[i] ?? 0
    const bestStop = INTERVAL_STOPS[best] ?? 0
    if (Math.abs(stop - seconds) < Math.abs(bestStop - seconds)) best = i
  }
  return best
}

/** Seconds of a stop index (clamped). */
export function stopToInterval(index: number): number {
  const i = Math.min(INTERVAL_STOPS.length - 1, Math.max(0, Math.round(index)))
  return INTERVAL_STOPS[i] ?? REPORT_INTERVAL.default
}

/** True for a whole number of seconds the server accepts. */
export function isValidInterval(seconds: number | null): seconds is number {
  return (
    seconds !== null &&
    Number.isInteger(seconds) &&
    seconds >= REPORT_INTERVAL.min &&
    seconds <= REPORT_INTERVAL.max
  )
}

/**
 * Rough data volume hint: reports per day at this interval. Shown so admins
 * see the cost of a 5 s interval on large fleets.
 */
export function reportsPerDay(seconds: number): number {
  return Math.round(86_400 / Math.max(REPORT_INTERVAL.min, seconds))
}
