import { describe, expect, it } from 'vitest'

import type { Subnet } from '@/api/types'

import { buildSubnetTree, flattenSubnetTree, parentIds } from './subnetTree'

function subnet(id: string, cidr: string, parent: string | null = null): Subnet {
  return {
    id,
    cidr,
    version: cidr.includes(':') ? 6 : 4,
    name: '',
    description: '',
    location: null,
    routed_to: null,
    vlan_id: null,
    gateway: null,
    dns_servers: [],
    is_public: false,
    tags: [],
    parent_subnet_id: parent,
    ranges: [],
    usage: {
      size: '256',
      assigned: 0,
      reserved: 0,
      dhcp: 0,
      deprecated: 0,
      free: '254',
      utilization_pct: 0,
    },
    created_at: '2026-01-01T00:00:00Z',
    updated_at: '2026-01-01T00:00:00Z',
  }
}

const list = [
  subnet('v6', '2001:db8::/48'),
  subnet('b', '10.0.1.0/24', 'a'),
  subnet('a', '10.0.0.0/16'),
  subnet('c', '10.0.0.0/24', 'a'),
  subnet('d', '10.0.0.0/26', 'c'),
  subnet('e', '192.168.0.0/24'),
  subnet('orphan', '172.16.5.0/24', 'missing'),
]

describe('buildSubnetTree', () => {
  it('nests by parent and sorts by address (IPv4 first)', () => {
    const roots = buildSubnetTree(list)
    expect(roots.map((n) => n.subnet.id)).toEqual(['a', 'orphan', 'e', 'v6'])
    const a = roots[0]
    expect(a?.children.map((n) => n.subnet.id)).toEqual(['c', 'b'])
    expect(a?.children[0]?.children.map((n) => n.subnet.id)).toEqual(['d'])
  })

  it('never loses subnets to a parent cycle', () => {
    const roots = buildSubnetTree([
      subnet('x', '10.0.0.0/24', 'y'),
      subnet('y', '10.0.0.0/25', 'x'),
    ])
    const rows = flattenSubnetTree(roots, new Set())
    expect(rows.map((r) => r.subnet.id).sort()).toEqual(['x', 'y'])
  })
})

describe('flattenSubnetTree', () => {
  const roots = buildSubnetTree(list)

  it('lists every row depth-first when nothing is collapsed', () => {
    const rows = flattenSubnetTree(roots, new Set())
    expect(rows.map((r) => `${r.subnet.id}:${r.depth}`)).toEqual([
      'a:0',
      'c:1',
      'd:2',
      'b:1',
      'orphan:0',
      'e:0',
      'v6:0',
    ])
    expect(rows[0]).toMatchObject({ childCount: 2, expanded: true })
  })

  it('hides the descendants of collapsed rows', () => {
    const rows = flattenSubnetTree(roots, new Set(['c']))
    expect(rows.map((r) => r.subnet.id)).toEqual(['a', 'c', 'b', 'orphan', 'e', 'v6'])
    expect(rows[1]).toMatchObject({ expanded: false, childCount: 1 })
    expect(flattenSubnetTree(roots, new Set(['a'])).map((r) => r.subnet.id)).toEqual([
      'a',
      'orphan',
      'e',
      'v6',
    ])
  })

  it('collects parents for collapse all', () => {
    expect([...parentIds(roots)].sort()).toEqual(['a', 'c'])
  })
})
