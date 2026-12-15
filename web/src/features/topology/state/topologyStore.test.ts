import { NodeChangeset } from '@xyflow/react'
import { afterEach, describe, expect, it } from 'vitest'

import { gridPositions, sampleGraph } from '../test/fixtures'
import { NODE_SIZE, STACK } from '../lib/constants'
import type { TopoFlowNode } from '../lib/types'
import { TopologyStore } from './topologyStore'

let store: TopologyStore

afterEach(() => store.dispose())

/** A store showing the sample graph with every node placed on a grid. */
function placedStore() {
  store = new TopologyStore('DOWN')
  const graph = sampleGraph()
  store.loadArrangement({ positions: new Map(), direction: 'DOWN', collapsed: [], viewport: null })
  store.setGraph(graph)
  store.applyComputed(gridPositions(graph), 'merge', false)
  return { graph, state: () => store.getState() }
}

describe('TopologyStore', () => {
  it('waits for positions, then renders the graph without marking it dirty', () => {
    store = new TopologyStore('DOWN')
    store.setGraph(sampleGraph())
    expect(store.getState().nodes).toHaveLength(0)
    expect(store.getState().missing).toHaveLength(9)
    store.applyComputed(gridPositions(sampleGraph()), 'merge', false)
    expect(store.getState().nodes).toHaveLength(9)
    expect(store.getState().missing).toHaveLength(0)
    expect(store.getState().dirty).toBe(false)
  })

  it('recolours a node on a realtime status without moving or rebuilding others', () => {
    const { state } = placedStore()
    const before = state().nodes
    store.setStatus('server:a', 'down', Date.now())
    const after = state().nodes
    const changed = after.filter((n, i) => n !== before[i]).map((n) => n.id)
    expect(changed).toEqual(['server:a'])
    expect(after.find((n) => n.id === 'server:a')?.data.status).toBe('down')
    expect(state().missing).toHaveLength(0)
    expect(state().dirty).toBe(false)
  })

  it('keeps positions and identities when the same graph is refetched', () => {
    const { state } = placedStore()
    const before = state().nodes
    store.setGraph(sampleGraph())
    expect(state().nodes.every((n, i) => n === before[i])).toBe(true)
  })

  it('slots new nodes from a refetch into their server list, keeping the others', () => {
    const { graph, state } = placedStore()
    const before = new Map(state().positions)
    const next = sampleGraph()
    next.nodes.push({ ...graph.nodes[4]!, id: 'vm:a3', ref_id: 'a3', label: 'zz-cache' })
    store.setGraph(next)
    expect(state().missing).toEqual(['vm:a3'])
    // ELK frame: server:a at (0,0) and the new VM 120px below it.
    store.applyComputed(
      new Map([
        ['server:a', { x: 0, y: 0 }],
        ['vm:a3', { x: 0, y: 120 }],
      ]),
      'merge',
      false,
    )
    // Right below the last item of the list, at the same indent.
    const lastItem = before.get('vm:a2')!
    expect(state().positions.get('vm:a3')).toEqual({
      x: lastItem.x,
      y: lastItem.y + NODE_SIZE.vm.height + STACK.gap,
    })
    for (const [id, xy] of before) expect(state().positions.get(id)).toEqual(xy)
    expect(state().fresh.has('vm:a3')).toBe(true)
    expect(state().dirty).toBe(false)
  })

  it('commits keyboard and drag-end moves, and marks the arrangement dirty', () => {
    const { state } = placedStore()
    const revision = state().revision
    store.applyNodeChanges(
      new NodeChangeset<TopoFlowNode>([
        { id: 'server:b', type: 'position', position: { x: 999, y: 7 }, dragging: false },
      ]),
    )
    expect(state().positions.get('server:b')).toEqual({ x: 999, y: 7 })
    expect(state().nodes.find((n) => n.id === 'server:b')?.position).toEqual({ x: 999, y: 7 })
    expect(state().dirty).toBe(true)
    expect(state().revision).toBe(revision + 1)
    // A later rebuild (status tick) must not put the node back.
    store.setStatus('server:b', 'up', Date.now())
    expect(state().nodes.find((n) => n.id === 'server:b')?.position).toEqual({ x: 999, y: 7 })
  })

  it('ignores drag frames and selection for the arrangement', () => {
    const { state } = placedStore()
    store.applyNodeChanges(
      new NodeChangeset<TopoFlowNode>([
        { id: 'server:b', type: 'position', position: { x: 5, y: 5 }, dragging: true },
        { id: 'server:a', type: 'select', selected: true },
      ]),
    )
    expect(state().dirty).toBe(false)
    expect(state().nodes.find((n) => n.id === 'server:a')?.selected).toBe(true)
    expect(state().positions.get('server:b')).not.toEqual({ x: 5, y: 5 })
  })

  it('defers a graph that arrives mid-drag until the drag settles', () => {
    const { state } = placedStore()
    store.applyNodeChanges(
      new NodeChangeset<TopoFlowNode>([
        { id: 'server:b', type: 'position', position: { x: 5, y: 5 }, dragging: true },
      ]),
    )
    const next = sampleGraph()
    next.nodes = next.nodes.filter((n) => n.id !== 'vm:a2')
    store.setGraph(next)
    expect(state().nodes.some((n) => n.id === 'vm:a2')).toBe(true)
    store.applyNodeChanges(
      new NodeChangeset<TopoFlowNode>([
        { id: 'server:b', type: 'position', position: { x: 6, y: 6 }, dragging: false },
      ]),
    )
    expect(state().nodes.some((n) => n.id === 'vm:a2')).toBe(false)
    expect(state().positions.get('server:b')).toEqual({ x: 6, y: 6 })
  })

  it('collapses and reveals subtrees as user changes', () => {
    const { state } = placedStore()
    store.toggleCollapse('server:a')
    expect(state().nodes.some((n) => n.id === 'vm:a1')).toBe(false)
    expect(state().dirty).toBe(true)
    store.reveal('container:c1')
    expect(state().collapsed.has('server:a')).toBe(false)
    expect(state().nodes.some((n) => n.id === 'container:c1')).toBe(true)
  })

  it('replaces every position on a full re-arrange and clears dirty once saved', () => {
    const { state } = placedStore()
    const arranged = new Map([...state().positions.keys()].map((id) => [id, { x: 1, y: 2 }]))
    store.applyComputed(arranged, 'replace', true)
    expect(state().nodes.every((n) => n.position.x === 1 && n.position.y === 2)).toBe(true)
    expect(state().dirty).toBe(true)
    store.markSaved(state().revision)
    expect(state().dirty).toBe(false)
  })
})
