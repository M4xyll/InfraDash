import { describe, expect, it } from 'vitest'

import { sampleGraph, topoNode } from '../test/fixtures'
import { easeOut, interpolatePositions } from './animate'
import { fallbackPositions } from './fallbackLayout'
import { parseLayoutOptions, serializeLayoutOptions } from './layoutOptions'
import { buildModel } from './model'
import { detailPathOf, memoryPct } from './nodeLinks'
import { searchNodes } from './search'
import { throughputLevel, uplinkVisual } from './throughput'
import { DEFAULT_PREFS, includeParam, parsePrefs } from './viewPrefs'

const model = buildModel(sampleGraph())

describe('uplink throughput encoding', () => {
  it('maps rates onto a log scale and clamps', () => {
    expect(throughputLevel(0)).toBe(0)
    expect(throughputLevel(Number.NaN)).toBe(0)
    expect(throughputLevel(1e3)).toBe(0)
    expect(throughputLevel(1e10)).toBe(1)
    expect(throughputLevel(1e20)).toBe(1)
    expect(throughputLevel(1e6)).toBeCloseTo(3 / 7)
  })

  it('draws idle links still and busy links thicker and faster', () => {
    expect(uplinkVisual(null, undefined)).toMatchObject({ idle: true })
    const slow = uplinkVisual(1e5, 0)
    const fast = uplinkVisual(5e8, 5e8)
    expect(slow.idle).toBe(false)
    expect(fast.width).toBeGreaterThan(slow.width)
    expect(fast.durationSec).toBeLessThan(slow.durationSec)
  })
})

describe('searchNodes', () => {
  it('ranks exact, then prefix, then other matches; every term must match', () => {
    const nodes = [
      topoNode('server:1', { label: 'web-2', data: { primary_ip: '10.0.0.9' } }),
      topoNode('server:2', { label: 'web' }),
      topoNode('vm:3', { label: 'old-web', data: { tags: ['prod'] } }),
      topoNode('vm:4', { label: 'db', sublabel: 'web tier' }),
    ]
    expect(searchNodes(nodes, 'web')).toEqual(['server:2', 'server:1', 'vm:3', 'vm:4'])
    expect(searchNodes(nodes, 'WEB prod')).toEqual(['vm:3'])
    expect(searchNodes(nodes, '10.0.0')).toEqual(['server:1'])
    expect(searchNodes(nodes, '   ')).toEqual([])
  })
})

describe('preferences', () => {
  it('validates stored prefs field by field', () => {
    expect(parsePrefs(null)).toEqual(DEFAULT_PREFS)
    expect(
      parsePrefs({ direction: 'UP', snapToGrid: true, include: { backups: false, x: 1 } }),
    ).toEqual({
      ...DEFAULT_PREFS,
      snapToGrid: true,
      include: { ...DEFAULT_PREFS.include, backups: false },
    })
  })

  it('builds the include parameter', () => {
    expect(includeParam({ containers: true, backups: false, storage: true })).toBe(
      'containers,storage',
    )
    expect(includeParam({ containers: false, backups: false, storage: false })).toBe('')
  })
})

describe('layout options', () => {
  it('reads free-form JSON defensively and round-trips', () => {
    expect(parseLayoutOptions(null)).toEqual({})
    expect(parseLayoutOptions([1])).toEqual({})
    expect(parseLayoutOptions({ direction: 'LEFT', collapsed: ['a', 3, ''] })).toEqual({
      collapsed: ['a'],
    })
    const saved = serializeLayoutOptions({ direction: 'RIGHT', collapsed: ['server:a'] })
    expect(parseLayoutOptions(saved)).toEqual({ direction: 'RIGHT', collapsed: ['server:a'] })
  })
})

describe('fallbackPositions', () => {
  it('places every node in tiers by containment depth', () => {
    const ids = model.nodes.map((n) => n.id)
    const out = fallbackPositions(model, ids, 'DOWN')
    expect(out.size).toBe(ids.length)
    const y = (id: string) => out.get(id)?.y ?? -1
    expect(y('internet')).toBe(0)
    expect(y('server:a')).toBeGreaterThan(y('location:paris'))
    expect(y('vm:a1')).toBeGreaterThan(y('server:a'))
    expect(y('container:c1')).toBeGreaterThan(y('vm:a1'))
  })
})

describe('arrange animation', () => {
  it('eases between layouts; new nodes start at their target', () => {
    expect(easeOut(0)).toBe(0)
    expect(easeOut(1)).toBe(1)
    expect(easeOut(2)).toBe(1)
    const from = new Map([['a', { x: 0, y: 0 }]])
    const to = new Map([
      ['a', { x: 100, y: 0 }],
      ['b', { x: 5, y: 5 }],
    ])
    expect(interpolatePositions(from, to, 0.5).get('a')?.x).toBeCloseTo(87.5)
    expect(interpolatePositions(from, to, 0.5).get('b')).toEqual({ x: 5, y: 5 })
    expect(interpolatePositions(from, to, 1).get('a')).toEqual({ x: 100, y: 0 })
  })
})

describe('node links', () => {
  it('points each node type at its page', () => {
    expect(detailPathOf(topoNode('vm:7'))).toBe('/assets/7')
    expect(detailPathOf(topoNode('storage_pool:p'))).toBe('/storage/pools/p')
    expect(detailPathOf(topoNode('backup_target:t'))).toBe('/backups')
    expect(detailPathOf(topoNode('internet'))).toBeNull()
  })

  it('prefers live memory over the graph value', () => {
    expect(memoryPct({ mem_used: 1, mem_total: 4 }, 90)).toBe(25)
    expect(memoryPct({ mem_used: null, mem_total: 4 }, 90)).toBe(90)
    expect(memoryPct(null, undefined)).toBeNull()
  })
})
