import type { EnergyHistory } from '@/api/types'

/** One point of the power chart; `watts: null` breaks the line. */
export interface PowerPoint {
  ts: string
  watts: number | null
}

/** Safety bound on synthetic points (a 30-day range has 240 steps). */
const MAX_POINTS = 2000

/**
 * Chart points on a regular grid. Steps without readings are absent from
 * the API response (the server was off or unreachable): a line drawn
 * straight across them would invent a consumption, and the chart's
 * category axis would squeeze the outage. Every missing step becomes a null
 * point, and so do the steps between `startMs` (the start of the range)
 * and the first reading.
 */
export function withGaps(
  history: Pick<EnergyHistory, 'points' | 'step_seconds'>,
  startMs?: number,
): PowerPoint[] {
  const step = history.step_seconds * 1000
  const points = history.points
    .map((p) => ({ ts: p.ts, watts: p.watts, at: Date.parse(p.ts) }))
    .filter((p) => Number.isFinite(p.at))
  if (step <= 0 || points.length === 0) return points.map(({ ts, watts }) => ({ ts, watts }))

  const out: PowerPoint[] = []
  const first = points[0]?.at ?? 0
  if (startMs !== undefined && Number.isFinite(startMs)) {
    const missing = Math.min(MAX_POINTS, Math.floor((first - startMs) / step))
    for (let i = missing; i >= 1; i--) {
      out.push({ ts: new Date(first - i * step).toISOString(), watts: null })
    }
  }
  let previous: number | null = null
  for (const p of points) {
    if (previous !== null) {
      for (let at = previous + step; p.at - at > step / 2; at += step) {
        if (out.length >= MAX_POINTS) break
        out.push({ ts: new Date(at).toISOString(), watts: null })
      }
    }
    out.push({ ts: p.ts, watts: p.watts })
    previous = p.at
  }
  return out
}

export interface PowerStats {
  average: number | null
  peak: number | null
  min: number | null
}

/** Mean, highest and lowest power over the points that have a value. */
export function powerStats(points: readonly { watts: number | null }[]): PowerStats {
  let sum = 0
  let n = 0
  let peak: number | null = null
  let min: number | null = null
  for (const p of points) {
    if (p.watts === null) continue
    sum += p.watts
    n++
    if (peak === null || p.watts > peak) peak = p.watts
    if (min === null || p.watts < min) min = p.watts
  }
  return { average: n > 0 ? sum / n : null, peak, min }
}
