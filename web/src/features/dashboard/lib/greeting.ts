import type { User } from '@/api/types'

/** Part of the day used to pick the header greeting. */
export type DayPart = 'night' | 'morning' | 'afternoon' | 'evening'

/** Local hour (0-23) to part of the day; the night ends at 5 so early birds get "morning". */
export function dayPart(hour: number): DayPart {
  const h = ((Math.floor(hour) % 24) + 24) % 24
  if (h < 5) return 'night'
  if (h < 12) return 'morning'
  if (h < 18) return 'afternoon'
  return 'evening'
}

/**
 * Name used in the greeting: the first word of the display name (people are
 * greeted by first name), else the username, else nothing.
 */
export function greetingName(user: Pick<User, 'display_name' | 'username'> | null | undefined) {
  const display = user?.display_name.trim().split(/\s+/)[0] ?? ''
  if (display) return display
  const username = user?.username.trim() ?? ''
  return username || null
}
