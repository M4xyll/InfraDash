import { describe, expect, it } from 'vitest'

import { hasAllPermissions, hasAnyPermission, hasPermission, PERMISSIONS } from './permissions'

describe('permissions', () => {
  it('grants everything to "*"', () => {
    expect(hasPermission(['*'], PERMISSIONS.usersWrite)).toBe(true)
    expect(hasAllPermissions(['*'], [PERMISSIONS.ipamRead, PERMISSIONS.ipamWrite])).toBe(true)
  })

  it('checks exact keys', () => {
    const granted = [PERMISSIONS.assetsRead, PERMISSIONS.ipamRead]
    expect(hasPermission(granted, PERMISSIONS.assetsRead)).toBe(true)
    expect(hasPermission(granted, PERMISSIONS.assetsWrite)).toBe(false)
    expect(hasPermission(undefined, PERMISSIONS.assetsRead)).toBe(false)
    expect(hasPermission([], PERMISSIONS.assetsRead)).toBe(false)
  })

  it('supports all/any lists', () => {
    const granted = [PERMISSIONS.storageRead]
    expect(hasAllPermissions(granted, [PERMISSIONS.storageRead, PERMISSIONS.storageWrite])).toBe(
      false,
    )
    expect(hasAnyPermission(granted, [PERMISSIONS.storageRead, PERMISSIONS.storageWrite])).toBe(
      true,
    )
    expect(hasAnyPermission(granted, [])).toBe(true)
    expect(hasAllPermissions(granted, [])).toBe(true)
    expect(hasAllPermissions(granted, PERMISSIONS.storageRead)).toBe(true)
  })
})
