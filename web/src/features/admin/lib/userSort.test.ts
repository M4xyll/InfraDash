import { describe, expect, it } from 'vitest'

import { parseUserSort } from './userSort'

describe('parseUserSort', () => {
  it('accepts the server allow-list, ascending or descending', () => {
    expect(parseUserSort('username')).toBe('username')
    expect(parseUserSort('-last_login_at')).toBe('-last_login_at')
    expect(parseUserSort('display_name')).toBe('display_name')
  })

  it('drops anything else', () => {
    expect(parseUserSort(undefined)).toBeUndefined()
    expect(parseUserSort('')).toBeUndefined()
    expect(parseUserSort('password_hash')).toBeUndefined()
    expect(parseUserSort('--username')).toBeUndefined()
    expect(parseUserSort('-')).toBeUndefined()
  })
})
