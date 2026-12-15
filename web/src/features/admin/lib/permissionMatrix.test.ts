import { describe, expect, it } from 'vitest'

import type { Permission } from '@/api/types'

import {
  checkState,
  grantableKeys,
  groupPermissions,
  isSubsetOf,
  normalizeSelection,
  permissionI18nId,
  permissionLevel,
  summarizePermissions,
  togglePermissions,
} from './permissionMatrix'

const catalog: Permission[] = [
  { key: 'overview:read', group: 'overview', description: '' },
  { key: 'assets:read', group: 'inventory', description: '' },
  { key: 'assets:write', group: 'inventory', description: '' },
  { key: 'ipam:read', group: 'network', description: '' },
  { key: 'ipam:write', group: 'network', description: '' },
  { key: 'metrics:read', group: 'network', description: '' },
  { key: 'ddos:read', group: 'network', description: '' },
  { key: 'audit:read', group: 'administration', description: '' },
]
const known = new Set(catalog.map((p) => p.key))

describe('permissionLevel', () => {
  it('reads the suffix', () => {
    expect(permissionLevel('assets:read')).toBe('read')
    expect(permissionLevel('assets:write')).toBe('write')
    expect(permissionLevel('*')).toBe('other')
  })
})

describe('groupPermissions', () => {
  it('keeps catalog order and splits columns', () => {
    const groups = groupPermissions(catalog)
    expect(groups.map((g) => g.id)).toEqual(['overview', 'inventory', 'network', 'administration'])
    const network = groups[2]
    expect(network?.read).toEqual(['ipam:read', 'metrics:read', 'ddos:read'])
    expect(network?.write).toEqual(['ipam:write'])
    expect(groups[0]?.write).toEqual([])
  })
})

describe('checkState', () => {
  it('is false for an empty column', () => {
    expect(checkState(new Set(['a']), [])).toBe(false)
  })
  it('reports all, some and none', () => {
    const keys = ['ipam:read', 'metrics:read']
    expect(checkState(new Set(keys), keys)).toBe(true)
    expect(checkState(new Set(['ipam:read']), keys)).toBe('indeterminate')
    expect(checkState(new Set(), keys)).toBe(false)
  })
})

describe('togglePermissions', () => {
  it('grants the matching read when granting write', () => {
    const next = togglePermissions(new Set(), ['assets:write'], true, known)
    expect([...next].sort()).toEqual(['assets:read', 'assets:write'])
  })
  it('revokes the matching write when revoking read', () => {
    const next = togglePermissions(
      new Set(['assets:read', 'assets:write', 'ipam:read']),
      ['assets:read'],
      false,
      known,
    )
    expect([...next]).toEqual(['ipam:read'])
  })
  it('does not imply keys outside the known set', () => {
    const next = togglePermissions(new Set(), ['ipam:write'], true, new Set(['ipam:write']))
    expect([...next]).toEqual(['ipam:write'])
  })
  it('revoking write keeps read', () => {
    const next = togglePermissions(
      new Set(['assets:read', 'assets:write']),
      ['assets:write'],
      false,
      known,
    )
    expect([...next]).toEqual(['assets:read'])
  })
  it('toggles a whole column at once', () => {
    const group = groupPermissions(catalog)[2]!
    const on = togglePermissions(new Set(), group.write, true, known)
    expect([...on].sort()).toEqual(['ipam:read', 'ipam:write'])
    const off = togglePermissions(new Set(group.read.concat(group.write)), group.read, false, known)
    expect(off.size).toBe(0)
  })
})

describe('normalizeSelection', () => {
  it('sorts in catalog order and keeps unknown keys last', () => {
    expect(
      normalizeSelection(new Set(['zzz:read', 'ipam:read', 'overview:read']), catalog),
    ).toEqual(['overview:read', 'ipam:read', 'zzz:read'])
  })
  it('lets * absorb everything', () => {
    expect(normalizeSelection(new Set(['*', 'ipam:read']), catalog)).toEqual(['*'])
  })
})

describe('isSubsetOf', () => {
  it('accepts anything for *', () => {
    expect(isSubsetOf(['*', 'assets:write'], ['*'])).toBe(true)
  })
  it('only grants * through *', () => {
    expect(isSubsetOf(['*'], ['assets:read', 'assets:write'])).toBe(false)
  })
  it('checks every key', () => {
    expect(isSubsetOf(['assets:read'], ['assets:read', 'ipam:read'])).toBe(true)
    expect(isSubsetOf(['assets:write'], ['assets:read'])).toBe(false)
    expect(isSubsetOf([], [])).toBe(true)
  })
})

describe('grantableKeys', () => {
  it('returns the whole catalog for *', () => {
    expect(grantableKeys(catalog, ['*']).size).toBe(catalog.length)
  })
  it('limits to held permissions', () => {
    expect([...grantableKeys(catalog, ['assets:read', 'nope:read'])]).toEqual(['assets:read'])
  })
})

describe('summarizePermissions', () => {
  it('detects full access', () => {
    expect(summarizePermissions(['*'], catalog)).toMatchObject({
      kind: 'full',
      count: 8,
      total: 8,
    })
  })
  it('detects read-only sets', () => {
    expect(summarizePermissions(['assets:read', 'ipam:read'], catalog)).toEqual({
      kind: 'readOnly',
      count: 2,
      total: 8,
      groups: ['inventory', 'network'],
    })
  })
  it('detects custom and empty sets', () => {
    expect(summarizePermissions(['assets:write'], catalog).kind).toBe('custom')
    expect(summarizePermissions([], catalog).kind).toBe('none')
  })
})

describe('permissionI18nId', () => {
  it('replaces separators', () => {
    expect(permissionI18nId('assets:read')).toBe('assets_read')
  })
})
