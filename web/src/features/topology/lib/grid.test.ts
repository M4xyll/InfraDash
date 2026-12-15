import { describe, expect, it } from 'vitest'

import type { TopoEdge, TopoNode, TopologyGraph } from '@/api/types'

import { GENERATED_AT, topoEdge, topoNode } from '../test/fixtures'
import { filterCollapsed } from './collapse'
import { GRID, LAYER_GAP, NODE_SIZE, STACK } from './constants'
import { fromElkResult, toElkGraph } from './elkGraph'
import {
  GRID_BLOCK_PREFIX,
  buildGridBlocks,
  gridSlots,
  gridSlotsOf,
  gutterOffset,
  laneLength,
  serverRows,
} from './grid'
import { buildModel } from './model'
import { gutterPath, roundedPolyline } from './paths'
import { buildStackBlocks } from './stacking'
import { buildFlowElements } from './transform'

/** internet → location:big with `count` servers (s0 hosts vm:v0), plus one location-less server. */
function bigLocation(count: number): TopologyGraph {
  const nodes: TopoNode[] = [topoNode('internet'), topoNode('location:big')]
  const edges: TopoEdge[] = []
  for (let i = 0; i < count; i++) {
    const id = `server:s${i}`
    nodes.push(topoNode(id, { parent: 'location:big' }))
    edges.push(topoEdge('contains', 'location:big', id), topoEdge('uplink', 'internet', id))
  }
  nodes.push(topoNode('vm:v0', { parent: 'server:s0' }), topoNode('server:lone'))
  edges.push(topoEdge('hosts', 'server:s0', 'vm:v0'), topoEdge('uplink', 'internet', 'server:lone'))
  return { nodes, edges, generated_at: GENERATED_AT }
}

const model = buildModel(bigLocation(10))
const everything = new Set(model.nodes.map((n) => n.id))

describe('laneLength', () => {
  it('keeps short rows whole', () => {
    expect(laneLength(1, 'DOWN')).toBe(1)
    expect(laneLength(GRID.threshold, 'DOWN')).toBe(GRID.threshold)
  })

  it('wraps long rows into balanced lanes', () => {
    expect(laneLength(10, 'DOWN')).toBe(5)
    expect(laneLength(25, 'DOWN')).toBe(7)
    expect(laneLength(150, 'DOWN')).toBe(17)
    // Left to right, cells are wide: fewer servers per column.
    expect(laneLength(25, 'RIGHT')).toBe(4)
  })
})

describe('serverRows / gridSlots', () => {
  it('groups servers by location, location-less ones together', () => {
    const rows = serverRows(model, everything)
    expect(rows.get('location:big')).toHaveLength(10)
    expect(rows.get('__none')).toEqual(['server:lone'])
  })

  it('places wrapped servers lane by lane, in graph order', () => {
    const slots = gridSlots(model, everything, 'DOWN')
    expect(slots.get('server:s0')).toEqual({ row: 'location:big', lane: 0, slot: 0 })
    expect(slots.get('server:s4')).toEqual({ row: 'location:big', lane: 0, slot: 4 })
    expect(slots.get('server:s5')).toEqual({ row: 'location:big', lane: 1, slot: 0 })
    expect(slots.has('server:lone')).toBe(false)
  })

  it('stops wrapping once the row is collapsed', () => {
    const visible = filterCollapsed(model, new Set(['location:big'])).ids
    expect(gridSlots(model, visible, 'DOWN').size).toBe(0)
  })

  it('memoises slots per visible subset and direction', () => {
    const subset = filterCollapsed(model, new Set())
    const first = gridSlotsOf(model, subset, 'DOWN')
    expect(gridSlotsOf(model, subset, 'DOWN')).toBe(first)
    expect(gridSlotsOf(model, subset, 'RIGHT')).not.toBe(first)
  })
})

describe('buildGridBlocks', () => {
  const stacks = buildStackBlocks(model, everything, 'DOWN')
  const [grid] = buildGridBlocks(model, everything, stacks, 'DOWN')
  const at = (id: string) => grid?.items.find((item) => item.id === id)
  const server = NODE_SIZE.server
  const listTop = server.height + LAYER_GAP.DOWN - STACK.lift

  it('lays the servers out in aligned columns, lists below their server', () => {
    expect(grid?.id).toBe(`${GRID_BLOCK_PREFIX}location:big`)
    expect(at('server:s0')).toEqual({ id: 'server:s0', dx: 0, dy: 0 })
    expect(at('server:s1')).toEqual({ id: 'server:s1', dx: server.width + GRID.slotGap, dy: 0 })
    expect(at('vm:v0')).toEqual({ id: 'vm:v0', dx: STACK.indent, dy: listTop })
    // The first lane is as deep as its deepest cell (s0 and its list).
    const laneDepth = listTop + NODE_SIZE.vm.height
    expect(at('server:s5')).toEqual({ id: 'server:s5', dx: 0, dy: laneDepth + GRID.laneGap })
    expect(grid?.width).toBe(5 * server.width + 4 * GRID.slotGap)
    expect(grid?.height).toBe(laneDepth + GRID.laneGap + server.height)
  })

  it('fills columns left to right, lists beside their server', () => {
    const right = buildStackBlocks(model, everything, 'RIGHT')
    const [column] = buildGridBlocks(model, everything, right, 'RIGHT')
    const find = (id: string) => column?.items.find((item) => item.id === id)
    expect(find('vm:v0')).toMatchObject({
      dx: server.width + LAYER_GAP.RIGHT - STACK.lift,
      dy: 0,
    })
    expect(find('server:s1')).toMatchObject({ dx: 0, dy: server.height + GRID.slotGap })
  })
})

describe('toElkGraph / fromElkResult with a wrapped row', () => {
  const input = toElkGraph(model, [...everything], model.edges, 'DOWN')
  const gridId = `${GRID_BLOCK_PREFIX}location:big`

  it('lays the row out as one block reached from its location', () => {
    const ids = input.graph.children?.map((c) => c.id) ?? []
    expect(ids).toContain(gridId)
    expect(ids).not.toContain('server:s3')
    expect(ids).not.toContain('vm:v0')
    expect(input.blocks).toHaveLength(0)
    const pairs = input.graph.edges?.map((e) => `${e.sources[0]}->${e.targets[0]}`) ?? []
    expect(pairs.filter((p) => p === `location:big->${gridId}`)).toHaveLength(1)
    expect(pairs.some((p) => p.endsWith('->vm:v0'))).toBe(false)
  })

  it('expands the block back into its servers and lists', () => {
    const result = {
      id: 'topology',
      children: [{ id: gridId, x: 100, y: 300, width: 10, height: 10 }],
    }
    const out = fromElkResult(result, input.blocks, 'DOWN', input.grids)
    expect(out.has(gridId)).toBe(false)
    expect(out.get('server:s0')).toEqual({ x: 100, y: 300 })
    expect(out.get('vm:v0')?.x).toBe(100 + STACK.indent)
  })
})

describe('gutter routing', () => {
  const slots = gridSlots(model, everything, 'DOWN')

  it('routes only edges into servers past the first lane', () => {
    const offset = -(NODE_SIZE.server.width / 2 + GRID.slotGap / 2)
    expect(gutterOffset(topoEdge('contains', 'location:big', 'server:s1'), slots, 'DOWN')).toBe(
      null,
    )
    expect(gutterOffset(topoEdge('contains', 'location:big', 'server:s6'), slots, 'DOWN')).toBe(
      offset,
    )
    expect(gutterOffset(topoEdge('uplink', 'internet', 'server:s6'), slots, 'DOWN')).toBe(offset)
    expect(gutterOffset(topoEdge('backup', 'server:s6', 'x'), slots, 'DOWN')).toBe(null)
  })

  it('passes the offset on to the React Flow edges', () => {
    const subset = filterCollapsed(model, new Set())
    const positions = new Map([...everything].map((id, i) => [id, { x: i * 300, y: i * 10 }]))
    const { edges } = buildFlowElements(model, subset, {
      direction: 'DOWN',
      collapsed: new Set(),
      positions,
    })
    const edge = (id: string) => edges.find((e) => e.id === id)?.data?.gutter
    expect(edge('contains:location:big->server:s7')).toBeLessThan(0)
    expect(edge('contains:location:big->server:s2')).toBe(null)
  })

  it('runs down the gutter and turns into the server above it', () => {
    const lead = LAYER_GAP.DOWN / 2
    const entry = GRID.laneGap / 2
    const routed = gutterPath(0, 0, 400, 500, -150, 'DOWN')
    expect(routed?.labelX).toBe(250)
    expect(routed?.labelY).toBe((lead + 500 - entry) / 2)
    expect(routed?.path.startsWith('M 0 0 L 0 30 Q 0 38 8 38 L 242 38')).toBe(true)
    expect(routed?.path.endsWith(`Q 400 ${500 - entry} 400 ${500 - entry + 8} L 400 500`)).toBe(
      true,
    )
  })

  it('mirrors the route left to right and gives up on servers moved before the source', () => {
    const routed = gutterPath(0, 0, 500, 400, -90, 'RIGHT')
    expect(routed?.path.startsWith(`M 0 0 L ${LAYER_GAP.RIGHT / 2 - 8} 0`)).toBe(true)
    expect(routed?.labelY).toBe(310)
    expect(gutterPath(0, 300, 400, 320, -150, 'DOWN')).toBeNull()
  })

  it('rounds corners without overshooting short segments', () => {
    expect(
      roundedPolyline(
        [
          [0, 0],
          [0, 4],
          [10, 4],
        ],
        8,
      ),
    ).toBe('M 0 0 L 0 2 Q 0 4 2 4 L 10 4')
    expect(
      roundedPolyline(
        [
          [0, 0],
          [0, 0],
          [5, 0],
        ],
        8,
      ),
    ).toBe('M 0 0 L 0 0 L 5 0')
  })
})
