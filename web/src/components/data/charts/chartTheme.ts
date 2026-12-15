import type { TimeRange } from '@/api/types'
import { formatDateFnsLocalized } from './timeFormat'

/**
 * Categorical series colours, in the validated order (CVD-safe adjacent
 * pairs in both themes). Assign in order, never cycle: a 9th series folds
 * into "Other".
 */
export const SERIES_COLORS = [
  'var(--c-chart-1)',
  'var(--c-chart-2)',
  'var(--c-chart-3)',
  'var(--c-chart-4)',
  'var(--c-chart-5)',
  'var(--c-chart-6)',
  'var(--c-chart-7)',
  'var(--c-chart-8)',
] as const

/** Colour of the n-th series (0-based). */
export function seriesColor(index: number): string {
  return SERIES_COLORS[Math.min(index, SERIES_COLORS.length - 1)] ?? 'var(--c-chart-1)'
}

export const chartAxis = {
  stroke: 'var(--c-chart-axis)',
  tick: { fill: 'var(--c-fg-subtle)', fontSize: 11 },
  tickLine: false,
  axisLine: false,
} as const

export const chartGrid = {
  stroke: 'var(--c-chart-grid)',
  strokeDasharray: undefined,
  vertical: false,
} as const

/** X tick label for a timestamp, adapted to the range. */
export function timeTick(range: TimeRange | undefined) {
  return (value: string | number) => {
    const fmt = range === '7d' || range === '30d' ? 'd MMM' : 'HH:mm'
    return formatDateFnsLocalized(value, fmt)
  }
}
