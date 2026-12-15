import type { UserSort, UserSortField } from '@/api/types'

const USER_SORT_FIELDS: readonly UserSortField[] = [
  'username',
  'email',
  'display_name',
  'created_at',
  'last_login_at',
]

/**
 * Narrows the `sort` read from the URL to a value `GET /users` accepts, so a
 * hand-edited link falls back to the default order instead of a 422.
 */
export function parseUserSort(value: string | null | undefined): UserSort | undefined {
  if (!value) return undefined
  const field = value.startsWith('-') ? value.slice(1) : value
  return (USER_SORT_FIELDS as readonly string[]).includes(field) ? (value as UserSort) : undefined
}
