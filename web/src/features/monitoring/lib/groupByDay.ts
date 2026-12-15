import { toDay } from './dateRange'

/** Items of one local calendar day, in their original order. */
export interface DayGroup<T> {
  /** "YYYY-MM-DD" (local). */
  day: string
  items: T[]
}

/**
 * Groups an already sorted list (newest first from the API) by local day.
 * Items with an invalid timestamp are dropped rather than invented a day.
 */
export function groupByDay<T>(items: readonly T[], timestamp: (item: T) => string): DayGroup<T>[] {
  const groups: DayGroup<T>[] = []
  let current: DayGroup<T> | undefined
  for (const item of items) {
    const t = Date.parse(timestamp(item))
    if (!Number.isFinite(t)) continue
    const day = toDay(t)
    if (current?.day !== day) {
      current = { day, items: [] }
      groups.push(current)
    }
    current.items.push(item)
  }
  return groups
}

/** "today", "yesterday" or null for older days (shown as a date). */
export function relativeDay(day: string, now: number): 'today' | 'yesterday' | null {
  if (day === toDay(now)) return 'today'
  const yesterday = new Date(now)
  yesterday.setDate(yesterday.getDate() - 1)
  return day === toDay(yesterday.getTime()) ? 'yesterday' : null
}
