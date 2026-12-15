import { Position } from '@xyflow/react'
import { describe, expect, it } from 'vitest'

import { gridPositions, sampleGraph } from '../test/fixtures'
import { filterCollapsed } from './collapse'
import { NODE_SIZE } from './constants'
import { buildModel } from './model'
import { buildFlowElements, effectiveAgent, effectiveStatus, handlePositions } from './transform'

const graph = sampleGraph()
const model = buildModel(graph)
const generatedAt = model.generatedAt
const all = filterCollapsed(model, new Set())
const positions = gridPositions(graph)

function build(overrides: Partial<Parameters<typeof buildFlowElements>[2]> = {}) {
  return buildFlowElements(model, all, {
    direction: 'DOWN',
    collapsed: new Set(),
    positions,
    ...overrides,
  })
}

describe('buildFlowElements', () => {
  it('turns every positioned node into a typed, fixed-size React Flow node', () => {
    const { nodes, edges, missing } = build()
    expect(missing).toEqual([])
    expect(nodes).toHaveLength(graph.nodes.length)
    const server = nodes.find((n) => n.id === 'server:a')
    expect(server).toMatchObject({
      type: 'server',
      position: positions.get('server:a'),
      width: NODE_SIZE.server.width,
      height: NODE_SIZE.server.height,
      sourcePosition: Position.Bottom,
      targetPosition: Position.Top,
      data: { status: 'up', agentOnline: true, childCount: 2, hiddenCount: 0, collapsed: false },
    })
    expect(edges).toHaveLength(graph.edges.length)
  })

  it('reports nodes without a position as missing and leaves their edges out', () => {
    const partial = new Map(positions)
    partial.delete('vm:a1')
    const { nodes, edges, missing } = build({ positions: partial })
    expect(missing).toEqual(['vm:a1'])
    expect(nodes.some((n) => n.id === 'vm:a1')).toBe(false)
    expect(edges.some((e) => e.source === 'vm:a1' || e.target === 'vm:a1')).toBe(false)
  })

  it('flips handles for a left-to-right tree', () => {
    const { nodes } = build({ direction: 'RIGHT' })
    expect(nodes[0]).toMatchObject({
      sourcePosition: Position.Right,
      targetPosition: Position.Left,
    })
    expect(handlePositions('DOWN')).toEqual({ source: Position.Bottom, target: Position.Top })
  })

  it('types edges and points uplinks at the live metrics of their server', () => {
    const { edges } = build()
    const uplink = edges.find((e) => e.id === 'uplink:internet->server:a')
    expect(uplink).toMatchObject({ type: 'uplink', focusable: false, selectable: false })
    expect(uplink?.data?.liveAssetId).toBe('a')
    expect(edges.find((e) => e.type === 'backup')?.data?.liveAssetId).toBeNull()
  })

  it('carries collapse state and hidden counts', () => {
    const collapsed = new Set(['server:a'])
    const { nodes } = buildFlowElements(model, filterCollapsed(model, collapsed), {
      direction: 'DOWN',
      collapsed,
      positions,
    })
    expect(nodes.find((n) => n.id === 'server:a')?.data).toMatchObject({
      collapsed: true,
      hiddenCount: 3,
    })
    expect(nodes.some((n) => n.id === 'vm:a1')).toBe(false)
  })

  it('marks search matches and fresh nodes with classes', () => {
    const { nodes } = build({ matches: new Set(['server:a', 'vm:a1']), fresh: new Set(['vm:a1']) })
    const byId = new Map(nodes.map((n) => [n.id, n]))
    expect(byId.get('server:a')?.className).toBe('topo-match')
    expect(byId.get('vm:a1')?.className).toBe('topo-match topo-fresh')
    expect(byId.get('server:b')?.className).toBeUndefined()
  })

  it('reuses unchanged node and edge objects, rebuilds only what changed', () => {
    const first = build()
    const previousNodes = new Map(first.nodes.map((n) => [n.id, n]))
    const previousEdges = new Map(first.edges.map((e) => [e.id, e]))
    const second = build({
      previousNodes,
      previousEdges,
      statusOverrides: new Map([['server:b', { status: 'up', at: generatedAt + 1 }]]),
    })
    const changed = second.nodes.filter((n) => n !== previousNodes.get(n.id)).map((n) => n.id)
    expect(changed).toEqual(['server:b'])
    expect(second.nodes.find((n) => n.id === 'server:b')?.data.status).toBe('up')
    expect(second.edges.every((e) => e === previousEdges.get(e.id))).toBe(true)
  })

  it('keeps React Flow state (selection, measurements) on rebuilt nodes', () => {
    const first = build()
    const selected = first.nodes.map((n) =>
      n.id === 'server:b' ? { ...n, selected: true, measured: { width: 10, height: 10 } } : n,
    )
    const second = build({
      previousNodes: new Map(selected.map((n) => [n.id, n])),
      statusOverrides: new Map([['server:b', { status: 'maintenance', at: generatedAt }]]),
    })
    expect(second.nodes.find((n) => n.id === 'server:b')).toMatchObject({
      selected: true,
      measured: { width: 10, height: 10 },
      data: { status: 'maintenance' },
    })
  })
})

describe('effective status and agent', () => {
  const server = model.byId.get('server:a')!

  it('applies realtime values only when newer than the graph', () => {
    expect(effectiveStatus(server, { status: 'down', at: generatedAt + 5 }, generatedAt)).toBe(
      'down',
    )
    expect(effectiveStatus(server, { status: 'down', at: generatedAt - 5 }, generatedAt)).toBe('up')
    expect(effectiveStatus(server, undefined, generatedAt)).toBe('up')
    expect(effectiveAgent(server, { online: false, at: generatedAt + 1 }, generatedAt)).toBe(false)
    expect(effectiveAgent(server, undefined, generatedAt)).toBe(true)
    expect(effectiveAgent(model.byId.get('vm:a1')!, undefined, generatedAt)).toBeNull()
  })
})
