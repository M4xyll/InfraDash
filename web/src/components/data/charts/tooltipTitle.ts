import { formatDateTime } from '@/lib/format'

/** Formats the hovered x value of a time series (timestamps by default). */
export function tooltipTitle(x: unknown): string {
  return typeof x === 'string' || typeof x === 'number' ? formatDateTime(x) : ''
}
