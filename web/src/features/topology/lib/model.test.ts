import { describe, expect, it } from 'vitest'

import { sampleGraph, topoEdge, topoNode } from '../test/fixtures'
import { assetIdOf, buildModel, descendantsOf, nodeIdForAsset, sameTopoNode } from './model'

describe('buildModel', () => {
  it('indexes nodes and containment', () => {
    const model = buildModel(sampleGraph())
    expect(model.nodes).toHaveLength(9)
    expect(model.parentOf.get('server:a')).toBe('location:paris')
    expect(model.parentOf.get('internet')).toBeNull()
    expect(model.childrenOf.get('server:a')).toEqual(['vm:a1', 'vm:a2'])
    expect(model.generatedAt).toBe(Date.parse('2026-12-01T10:00:00Z'))
  })

  it('drops duplicate nodes, dangling, self and duplicate edges', () => {
    const graph = {
      nodes: [topoNode('server:a'), topoNode('server:a', { label: 'dup' }), topoNode('vm:x')],
      edges: [
        topoEdge('hosts', 'server:a', 'vm:x'),
        topoEdge('hosts', 'server:a', 'vm:x'),
        topoEdge('hosts', 'server:a', 'vm:gone'),
        topoEdge('hosts', 'vm:x', 'vm:x'),
      ],
      generated_at: 'not a date',
    }
    const model = buildModel(graph)
    expect(model.nodes.map((n) => n.label)).toEqual(['server:a', 'vm:x'])
    expect(model.edges).toHaveLength(1)
    expect(model.generatedAt).toBe(0)
  })

  it('falls back to containment edges when parent is missing, and cuts cycles', () => {
    const graph = {
      nodes: [
        topoNode('server:a', { parent: 'vm:b' }),
        topoNode('vm:b', { parent: 'server:a' }),
        topoNode('vm:c'),
      ],
      edges: [topoEdge('hosts', 'server:a', 'vm:c'), topoEdge('backup', 'vm:b', 'vm:c')],
      generated_at: '2026-12-01T10:00:00Z',
    }
    const model = buildModel(graph)
    expect(model.parentOf.get('vm:c')).toBe('server:a')
    // One link of the a ↔ b cycle is cut so walks terminate.
    const roots = ['server:a', 'vm:b'].filter((id) => model.parentOf.get(id) === null)
    expect(roots).toHaveLength(1)
  })

  it('reuses unchanged nodes and edges of the previous model', () => {
    const first = buildModel(sampleGraph())
    const next = sampleGraph()
    next.nodes[3] = { ...next.nodes[3]!, status: 'up' }
    const second = buildModel(next, first)
    expect(second.byId.get('server:a')).toBe(first.byId.get('server:a'))
    expect(second.byId.get('server:b')).not.toBe(first.byId.get('server:b'))
    expect(second.edges[0]).toBe(first.edges[0])
  })
})

describe('sameTopoNode', () => {
  it('treats null and absent data fields alike and compares tags by value', () => {
    const a = topoNode('server:a', { data: { tags: ['x'], cpu_pct: 3 } })
    const b = topoNode('server:a', {
      data: { tags: ['x'], cpu_pct: 3, rx_bps: null as unknown as undefined },
    })
    expect(sameTopoNode(a, b)).toBe(true)
    expect(sameTopoNode(a, topoNode('server:a', { data: { tags: ['y'], cpu_pct: 3 } }))).toBe(false)
    expect(sameTopoNode(a, topoNode('server:a', { data: { tags: ['x'] } }))).toBe(false)
  })
})

describe('tree helpers', () => {
  it('lists descendants depth-first', () => {
    const model = buildModel(sampleGraph())
    expect(descendantsOf(model, 'location:paris')).toEqual([
      'server:a',
      'vm:a1',
      'container:c1',
      'vm:a2',
      'backup_target:t1',
    ])
    expect(descendantsOf(model, 'container:c1')).toEqual([])
  })

  it('maps nodes to assets and back', () => {
    expect(assetIdOf(topoNode('vm:42'))).toBe('42')
    expect(assetIdOf(topoNode('storage_pool:7'))).toBeNull()
    expect(nodeIdForAsset('server', 'abc')).toBe('server:abc')
  })
})
