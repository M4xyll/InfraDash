import { describe, expect, it } from 'vitest'

import type { AssetTree, Location } from '@/api/types'

import { node } from './fixtures.test-utils'
import {
  countNodes,
  expandableKeys,
  filterGroups,
  filterNodes,
  flattenTree,
  parentRowIndex,
  statusCounts,
  treeGroups,
  UNASSIGNED_KEY,
} from './tree'

function location(id: string, name: string): Location {
  return {
    id,
    name,
    kind: 'datacenter',
    provider: '',
    address: '',
    city: '',
    country_code: '',
    notes: '',
    asset_count: 0,
    created_at: '',
    updated_at: '',
  }
}

const tree: AssetTree = {
  locations: [
    {
      location: location('l2', 'Roubaix'),
      assets: [node('rbx-1', 'server', 'up', [node('rbx-vm', 'vm', 'degraded')])],
    },
    {
      location: location('l1', 'Paris'),
      assets: [
        node('par-1', 'server', 'up', [
          node('web', 'vm', 'up', [node('nginx', 'container', 'down')]),
          node('db', 'vm', 'up'),
        ]),
        node('par-2', 'server', 'maintenance'),
      ],
    },
  ],
  unassigned: [node('lab', 'server', 'unknown')],
}

describe('treeGroups', () => {
  it('sorts locations by name and appends the unassigned group', () => {
    expect(treeGroups(tree).map((g) => g.key)).toEqual(['loc:l1', 'loc:l2', UNASSIGNED_KEY])
  })

  it('omits an empty unassigned group', () => {
    expect(treeGroups({ ...tree, unassigned: [] }).map((g) => g.key)).toEqual(['loc:l1', 'loc:l2'])
  })
})

describe('filtering', () => {
  const groups = treeGroups(tree)

  it('keeps matches and their ancestors only', () => {
    const paris = groups[0]!.nodes
    const out = filterNodes(paris, { q: 'NGINX', status: null })
    expect(out).toHaveLength(1)
    expect(out[0]!.id).toBe('par-1')
    expect(out[0]!.children.map((c) => c.id)).toEqual(['web'])
    expect(out[0]!.children[0]!.children.map((c) => c.id)).toEqual(['nginx'])
  })

  it('keeps the whole subtree of a matching node', () => {
    const paris = groups[0]!.nodes
    const out = filterNodes(paris, { q: 'par-1', status: null })
    expect(out).toEqual([paris[0]])
  })

  it('filters by status and drops empty groups', () => {
    const out = filterGroups(groups, { q: '', status: 'degraded' })
    expect(out.map((g) => g.key)).toEqual(['loc:l2'])
  })

  it('keeps untouched branches by identity', () => {
    const paris = groups[0]!.nodes
    const out = filterNodes(paris, { q: 'par-1', status: null })
    expect(out[0]).toBe(paris[0])
  })

  it('returns everything for an empty filter', () => {
    expect(filterGroups(groups, { q: '  ', status: null })).toHaveLength(3)
  })
})

describe('counting', () => {
  it('counts every level', () => {
    const paris = treeGroups(tree)[0]!.nodes
    expect(countNodes(paris)).toBe(5)
    expect(statusCounts(paris)).toEqual({
      up: 3,
      down: 1,
      degraded: 0,
      unknown: 0,
      maintenance: 1,
      monitoring_off: 0,
    })
  })
})

describe('flattenTree', () => {
  const groups = treeGroups(tree)

  it('shows only expanded branches', () => {
    const rows = flattenTree(groups, new Set(['loc:l1']))
    expect(rows.map((r) => r.key)).toEqual(['loc:l1', 'par-1', 'par-2', 'loc:l2', UNASSIGNED_KEY])
    expect(rows[1]).toMatchObject({ depth: 1, expandable: true, expanded: false })
    expect(rows[2]).toMatchObject({ expandable: false })
  })

  it('expands everything on demand', () => {
    const rows = flattenTree(groups, new Set(), true)
    expect(rows).toHaveLength(3 + 5 + 2 + 1)
    const nginx = rows.find((r) => r.key === 'nginx')
    expect(nginx?.depth).toBe(3)
  })

  it('reports group totals', () => {
    const [paris] = flattenTree(groups, new Set())
    expect(paris).toMatchObject({ type: 'group', total: 5 })
  })

  it('finds parents and expandable keys', () => {
    const rows = flattenTree(groups, new Set(expandableKeys(groups)))
    const nginx = rows.findIndex((r) => r.key === 'nginx')
    expect(rows[parentRowIndex(rows, nginx)]?.key).toBe('web')
    expect(parentRowIndex(rows, 0)).toBe(-1)
    expect(expandableKeys(groups)).toEqual([
      'loc:l1',
      'par-1',
      'web',
      'loc:l2',
      'rbx-1',
      UNASSIGNED_KEY,
    ])
  })
})
