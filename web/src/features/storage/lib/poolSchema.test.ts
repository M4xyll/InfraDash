import { describe, expect, it } from 'vitest'

import type { StoragePool } from '@/api/types'

import {
  allocationDefaults,
  allocationSchema,
  poolDefaults,
  poolSchema,
  toCreateAllocationRequest,
  toCreatePoolRequest,
  toUpdatePoolRequest,
} from './poolSchema'

const LOC = '0b8f5a0e-2f3c-4d1e-9a7b-6c5d4e3f2a1b'

const pool = (source: StoragePool['source']): StoragePool => ({
  id: 'p1',
  asset: null,
  location: null,
  name: 'local-zfs',
  type: 'zfs',
  total_bytes: 1000,
  used_bytes: 100,
  free_bytes: 900,
  allocated_bytes: 0,
  usage_pct: 10,
  overcommit_pct: 0,
  shared: false,
  content: ['images'],
  enabled: true,
  source,
  external_ref: null,
  notes: '',
  allocation_count: 0,
  created_at: '2026-01-01T00:00:00Z',
  updated_at: '2026-01-01T00:00:00Z',
})

describe('poolSchema', () => {
  it('requires a name and a total', () => {
    const result = poolSchema.safeParse(poolDefaults())
    expect(result.success).toBe(false)
    const paths = result.error?.issues.map((i) => i.path.join('.'))
    expect(paths).toEqual(expect.arrayContaining(['name', 'total_bytes']))
  })

  it('rejects used above total', () => {
    const result = poolSchema.safeParse({
      ...poolDefaults(),
      name: 'a',
      total_bytes: 10,
      used_bytes: 20,
    })
    expect(result.error?.issues[0]).toMatchObject({
      path: ['used_bytes'],
      message: 'storage:form.errors.usedAboveTotal',
    })
  })

  it('builds the create body with zero defaults', () => {
    const values = poolSchema.parse({
      ...poolDefaults(),
      name: 'nas-01',
      type: 'nas',
      total_bytes: 2048,
    })
    expect(toCreatePoolRequest(values)).toMatchObject({
      name: 'nas-01',
      type: 'nas',
      total_bytes: 2048,
      used_bytes: 0,
      enabled: true,
    })
  })

  it('only sends location and notes for discovered pools', () => {
    const values = poolSchema.parse({
      ...poolDefaults(pool('proxmox')),
      location_id: LOC,
      notes: 'rack 4',
    })
    expect(toUpdatePoolRequest(values, pool('proxmox'))).toEqual({
      location_id: LOC,
      notes: 'rack 4',
    })
    expect(Object.keys(toUpdatePoolRequest(values, pool('manual')))).toContain('total_bytes')
  })

  it('omits an unchanged (possibly inherited) location', () => {
    const located = { ...pool('proxmox'), location: { id: LOC, name: 'Paris' } }
    const values = poolSchema.parse({ ...poolDefaults(located), notes: 'rack 4' })
    expect(toUpdatePoolRequest(values, located)).toEqual({ notes: 'rack 4' })
    const cleared = poolSchema.parse({ ...poolDefaults(located), location_id: null })
    expect(toUpdatePoolRequest(cleared, located)).toMatchObject({ location_id: null })
  })
})

describe('allocationSchema', () => {
  it('requires a size and maps the pool id', () => {
    expect(allocationSchema.safeParse(allocationDefaults()).success).toBe(false)
    const values = allocationSchema.parse({
      ...allocationDefaults(),
      size_bytes: 512,
      name: 'vm-101-disk-0',
    })
    expect(toCreateAllocationRequest('p1', values)).toEqual({
      pool_id: 'p1',
      asset_id: null,
      name: 'vm-101-disk-0',
      size_bytes: 512,
      notes: '',
    })
  })
})
