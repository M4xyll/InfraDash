import { describe, expect, it } from 'vitest'

import { parseSort, parseSource, parseStatus, toAssetListParams } from './assetFilters'

const base = { q: '', sort: undefined, limit: 50, offset: 0, filters: {} }

describe('toAssetListParams', () => {
  it('always sends the kind, sort and page', () => {
    expect(toAssetListParams('vm', base)).toEqual({
      kind: 'vm',
      sort: 'name',
      limit: 50,
      offset: 0,
    })
  })

  it('keeps valid filters and trims the search', () => {
    const params = toAssetListParams('server', {
      ...base,
      q: '  10.0.0.1 ',
      sort: '-status',
      offset: 100,
      filters: { status: 'down', source: 'agent', location_id: 'loc-1', tag: 'prod' },
    })
    expect(params).toEqual({
      kind: 'server',
      q: '10.0.0.1',
      sort: '-status',
      limit: 50,
      offset: 100,
      status: 'down',
      source: 'agent',
      location_id: 'loc-1',
      tag: 'prod',
    })
  })

  it('drops hand-edited values the API would reject', () => {
    const params = toAssetListParams('container', {
      ...base,
      sort: 'hostname',
      filters: { status: 'exploded', source: 'csv', tag: ' ' },
    })
    expect(params).toEqual({ kind: 'container', sort: 'name', limit: 50, offset: 0 })
  })
})

describe('parsers', () => {
  it('narrow URL values', () => {
    expect(parseStatus('maintenance')).toBe('maintenance')
    expect(parseStatus(undefined)).toBeNull()
    expect(parseSource('proxmox')).toBe('proxmox')
    expect(parseSource('PROXMOX')).toBeNull()
    expect(parseSort('-created_at')).toBe('-created_at')
    expect(parseSort(null)).toBe('name')
  })
})
