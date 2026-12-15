import { describe, expect, it } from 'vitest'

import { sampleGraph, topoEdge, topoNode } from '../test/fixtures'
import { filterCollapsed } from './collapse'
import { NODE_SIZE, STACK } from './constants'
import { LAYOUT_EDGE_PREFIX, fromElkResult, toElkGraph } from './elkGraph'
import { buildModel } from './model'
import { elbowPath } from './paths'
import {
  STACK_BLOCK_PREFIX,
  alignStackBlocks,
  buildStackBlocks,
  expandStackBlocks,
  insertIntoStacks,
  stackLists,
} from './stacking'

const model = buildModel(sampleGraph())
const everything = new Set(model.nodes.map((n) => n.id))

describe('stack owners', () => {
  it('lists VMs, containers and pools under their server', () => {
    expect(model.stackOwner.get('vm:a1')).toBe('server:a')
    expect(model.stackOwner.get('container:c1')).toBe('server:a')
    expect(model.stackOwner.get('storage_pool:p1')).toBe('server:b')
    expect(model.stackOwner.has('server:a')).toBe(false)
    expect(model.stackOwner.has('backup_target:t1')).toBe(false)
  })
})

describe('stackLists', () => {
  it('orders items depth-first with their nesting depth', () => {
    expect(stackLists(model, everything).get('server:a')).toEqual([
      { id: 'vm:a1', depth: 1 },
      { id: 'container:c1', depth: 2 },
      { id: 'vm:a2', depth: 1 },
    ])
  })

  it('skips hidden items', () => {
    const visible = filterCollapsed(model, new Set(['vm:a1'])).ids
    expect(
      stackLists(model, visible)
        .get('server:a')
        ?.map((i) => i.id),
    ).toEqual(['vm:a1', 'vm:a2'])
  })
})

describe('stack blocks', () => {
  it('indents nested items and is at least as wide as the server top-down', () => {
    const [block] = buildStackBlocks(model, everything, 'DOWN')
    expect(block?.id).toBe(`${STACK_BLOCK_PREFIX}server:a`)
    expect(block?.items).toEqual([
      { id: 'vm:a1', dx: STACK.indent, dy: 0 },
      { id: 'container:c1', dx: STACK.indent + STACK.nestedIndent, dy: 48 },
      { id: 'vm:a2', dx: STACK.indent, dy: 86 },
    ])
    expect(block?.width).toBe(NODE_SIZE.server.width)
    expect(block?.height).toBe(86 + NODE_SIZE.vm.height)
  })

  it('expands laid-out blocks into item positions', () => {
    const blocks = buildStackBlocks(model, everything, 'DOWN')
    const out = expandStackBlocks(
      new Map([[`${STACK_BLOCK_PREFIX}server:a`, { x: 100, y: 500 }]]),
      blocks,
      'DOWN',
    )
    expect(out.has(`${STACK_BLOCK_PREFIX}server:a`)).toBe(false)
    expect(out.get('vm:a1')).toEqual({ x: 100 + STACK.indent, y: 500 - STACK.lift })
    expect(out.get('container:c1')).toEqual({
      x: 100 + STACK.indent + STACK.nestedIndent,
      y: 500 - STACK.lift + 48,
    })
  })

  it('starts lists at the block edge left to right', () => {
    const blocks = buildStackBlocks(model, everything, 'RIGHT')
    const out = expandStackBlocks(
      new Map([[`${STACK_BLOCK_PREFIX}server:b`, { x: 400, y: 10 }]]),
      blocks,
      'RIGHT',
    )
    expect(out.get('storage_pool:p1')).toEqual({ x: 400 - STACK.lift, y: 10 })
  })
})

describe('toElkGraph', () => {
  it('lays out a tree of internet, locations, servers and list blocks', () => {
    const { graph, blocks } = toElkGraph(
      model,
      model.nodes.map((n) => n.id),
      model.edges,
      'DOWN',
    )
    expect(graph.layoutOptions?.['elk.direction']).toBe('DOWN')
    const ids = graph.children?.map((c) => c.id) ?? []
    expect(ids).not.toContain('vm:a1')
    expect(ids).toContain(`${STACK_BLOCK_PREFIX}server:a`)
    expect(graph.children?.find((c) => c.id === 'server:a')).toMatchObject({
      width: 256,
      height: 124,
    })
    expect(blocks).toHaveLength(2)

    const edges = (graph.edges ?? []).map((e) => `${e.sources[0]}->${e.targets[0]}`)
    expect(edges).toContain('internet->location:paris')
    // server:b has no location: it hangs from the invisible anchor, not from an uplink.
    expect(edges).toContain(`${LAYOUT_EDGE_PREFIX}unassigned->server:b`)
    expect(edges).not.toContain('internet->server:a')
    // Containment edges into the list collapse into one server → block edge.
    expect(edges.filter((e) => e === `server:a->${STACK_BLOCK_PREFIX}server:a`)).toHaveLength(1)
    expect(new Set(edges).size).toBe(edges.length)
  })

  it('keeps uplinks when there is no location to hang servers from', () => {
    const flat = buildModel({
      nodes: [topoNode('internet'), topoNode('server:x')],
      edges: [topoEdge('uplink', 'internet', 'server:x')],
      generated_at: '2026-12-01T10:00:00Z',
    })
    const { graph } = toElkGraph(flat, ['internet', 'server:x'], flat.edges, 'RIGHT')
    expect(graph.edges?.map((e) => e.id)).toEqual(['uplink:internet->server:x'])
  })

  it('reads positions back, dropping layout-only nodes and expanding blocks', () => {
    const { blocks } = toElkGraph(
      model,
      model.nodes.map((n) => n.id),
      model.edges,
      'DOWN',
    )
    const result = {
      id: 'root',
      children: [
        { id: 'server:a', x: 10.4, y: 20.6 },
        { id: `${LAYOUT_EDGE_PREFIX}unassigned`, x: 0, y: 0 },
        { id: `${STACK_BLOCK_PREFIX}server:a`, x: 10, y: 200 },
        { id: 'pending' },
      ],
    }
    const out = fromElkResult(result, blocks, 'DOWN')
    expect(out.get('server:a')).toEqual({ x: 10, y: 21 })
    expect(out.has(`${LAYOUT_EDGE_PREFIX}unassigned`)).toBe(false)
    expect(out.get('vm:a2')).toEqual({ x: 10 + STACK.indent, y: 200 - STACK.lift + 86 })
    expect(out.has('pending')).toBe(false)
  })
})

describe('alignStackBlocks', () => {
  const blocks = buildStackBlocks(model, everything, 'DOWN')
  const listId = `${STACK_BLOCK_PREFIX}server:a`
  const rect = (x: number, y: number) => ({ x, y, width: 256, height: 100 })

  it('pulls a list shifted by ELK back under its server when the space is free', () => {
    const rects = new Map([
      ['server:a', rect(0, 0)],
      [listId, rect(140, 200)],
    ])
    expect(alignStackBlocks(rects, blocks, 'DOWN').get(listId)).toEqual(rect(0, 200))
  })

  it('keeps the shifted list when a neighbour occupies the space under the server', () => {
    const rects = new Map([
      ['server:a', rect(0, 0)],
      [listId, rect(280, 200)],
      ['backup_target:t1', rect(-100, 220)],
    ])
    expect(alignStackBlocks(rects, blocks, 'DOWN').get(listId)).toEqual(rect(280, 200))
  })

  it('leaves left-to-right layouts alone', () => {
    const rects = new Map([
      ['server:a', rect(0, 0)],
      [listId, rect(400, 60)],
    ])
    expect(alignStackBlocks(rects, blocks, 'RIGHT').get(listId)).toEqual(rect(400, 60))
  })
})

describe('insertIntoStacks', () => {
  const positions = new Map([
    ['vm:a1', { x: 32, y: 0 }],
    ['container:c1', { x: 56, y: 48 }],
    ['vm:a2', { x: 32, y: 86 }],
  ])

  it('slots a new item below its predecessor and pushes the rest of the list down', () => {
    // vm:a1 was collapsed when the layout was saved: its container is new,
    // and ELK placed it somewhere unrelated.
    const merged = new Map(positions)
    merged.set('container:c1', { x: 900, y: 999 })
    const out = insertIntoStacks(model, everything, merged, new Set(['container:c1']))
    expect(out.get('vm:a1')).toEqual({ x: 32, y: 0 })
    expect(out.get('container:c1')).toEqual({ x: 56, y: 48 })
    expect(out.get('vm:a2')).toEqual({ x: 32, y: 86 + NODE_SIZE.container.height + STACK.gap })
  })

  it('gives a new first item the slot of the first existing one', () => {
    const merged = new Map(positions)
    merged.set('vm:a1', { x: -500, y: -500 })
    merged.delete('container:c1')
    const visible = new Set([...everything].filter((id) => id !== 'container:c1'))
    const out = insertIntoStacks(model, visible, merged, new Set(['vm:a1']))
    expect(out.get('vm:a1')).toEqual({ x: 32, y: 86 })
    expect(out.get('vm:a2')).toEqual({ x: 32, y: 86 + NODE_SIZE.vm.height + STACK.gap })
  })

  it('leaves lists made only of new items as laid out', () => {
    const out = insertIntoStacks(
      model,
      everything,
      positions,
      new Set(['vm:a1', 'container:c1', 'vm:a2']),
    )
    expect(out).toEqual(positions)
  })
})

describe('elbowPath', () => {
  it('runs down the spine and turns into the item', () => {
    // Host spine at x=0, item 16px right of it (a server's list).
    expect(elbowPath(0, 0, 16, 50, 16)).toBe('M 0 0 L 0 42 Q 0 50 8 50 L 16 50')
  })

  it('jogs over to the list spine when the list was shifted', () => {
    const path = elbowPath(0, 0, 116, 80, 16)
    // Drops 16px, moves right to x=100 (the list spine), then runs down.
    expect(path).toBe(
      'M 0 0 L 0 8 Q 0 16 8 16 L 92 16 Q 100 16 100 24 L 100 72 Q 100 80 108 80 L 116 80',
    )
  })

  it('gives up when the item is above the host', () => {
    expect(elbowPath(0, 100, 16, 50, 16)).toBeNull()
    expect(elbowPath(0, 100, 216, 110, 16)).toBeNull()
  })
})
