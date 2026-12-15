import type { BandwidthPoint } from '@/api/types'

/** Geometry inputs of the rolling traffic chart (SVG user units). */
export interface ChartFrame {
  /** Time domain, epoch ms. */
  from: number
  to: number
  /** Value domain top (bits per second); the bottom is 0. */
  max: number
  width: number
  height: number
  /** A gap longer than this between two samples breaks the line (lost connection). */
  gapMs: number
}

/** Line and area paths of one series plus the position of its last point. */
export interface SeriesPaths {
  line: string
  area: string
  end: { x: number; y: number } | null
}

const round = (v: number) => Math.round(v * 100) / 100

/**
 * Builds the paths of one series. Points outside the time domain are skipped;
 * values are clamped to [0, max] so a spike never draws outside the frame.
 */
export function seriesPaths(
  points: readonly BandwidthPoint[],
  key: 'rx_bps' | 'tx_bps',
  frame: ChartFrame,
): SeriesPaths {
  const span = Math.max(1, frame.to - frame.from)
  const top = frame.max > 0 ? frame.max : 1
  const x = (ts: number) => round(((ts - frame.from) / span) * frame.width)
  const y = (v: number) => round(frame.height * (1 - Math.min(Math.max(v, 0), top) / top))

  let line = ''
  let area = ''
  let segment: { startX: number; lastX: number } | null = null
  let prevTs = -Infinity
  let end: SeriesPaths['end'] = null
  const close = () => {
    if (segment) area += `L${segment.lastX},${frame.height}L${segment.startX},${frame.height}Z`
    segment = null
  }

  for (const p of points) {
    const ts = Date.parse(p.ts)
    const value = p[key]
    if (!Number.isFinite(ts) || ts < frame.from || ts > frame.to || !Number.isFinite(value))
      continue
    if (segment && ts - prevTs > frame.gapMs) close()
    const px = x(ts)
    const py = y(value)
    if (!segment) {
      line += `M${px},${py}`
      area += `M${px},${frame.height}L${px},${py}`
      segment = { startX: px, lastX: px }
    } else {
      line += `L${px},${py}`
      area += `L${px},${py}`
      segment.lastX = px
    }
    prevTs = ts
    end = { x: px, y: py }
  }
  close()
  return { line, area, end }
}

/**
 * Top of the value axis: the capacity when it is known and not dwarfing the
 * traffic, otherwise the peak with headroom, rounded to a "nice" number.
 */
export function chartMax(points: readonly BandwidthPoint[], capacityBps: number | null): number {
  let peak = 0
  for (const p of points) peak = Math.max(peak, p.rx_bps, p.tx_bps)
  const target =
    capacityBps && capacityBps > 0 && peak > capacityBps * 0.2
      ? Math.max(capacityBps, peak)
      : peak * 1.2
  return niceCeil(Math.max(target, 1_000))
}

/** Smallest 1/2/2.5/5 × 10^n not below `value`. */
export function niceCeil(value: number): number {
  if (!(value > 0)) return 1
  const exp = Math.floor(Math.log10(value))
  const base = 10 ** exp
  for (const step of [1, 2, 2.5, 5, 10]) {
    if (step * base >= value) return step * base
  }
  return 10 * base
}

/**
 * Time covered by the samples inside [from, to] (newest minus oldest, in ms).
 * Without history (kiosk tokens) the chart starts empty and fills in from
 * live events; a short coverage means "still filling", not "no traffic".
 */
export function coveredSpan(points: readonly BandwidthPoint[], from: number, to: number): number {
  let first = Infinity
  let last = -Infinity
  for (const p of points) {
    const ts = Date.parse(p.ts)
    if (!Number.isFinite(ts) || ts < from || ts > to) continue
    first = Math.min(first, ts)
    last = Math.max(last, ts)
  }
  return last > first ? last - first : 0
}

/**
 * Right edge of the time domain: now, or the newest sample when it is ahead
 * (the shared clock ticks once a second and the server clock may run a little
 * fast), so the latest sample is never clipped off the chart.
 */
export function frameEnd(points: readonly BandwidthPoint[], now: number): number {
  const newest = Date.parse(points.at(-1)?.ts ?? '')
  return Number.isFinite(newest) ? Math.max(now, newest) : now
}
