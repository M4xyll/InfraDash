import type { TopoEdge } from '@/api/types'
import type { ElkExtendedEdge, ElkNode, LayoutOptions } from '@/lib/elk/elk'

import { LAYER_GAP, NODE_SIZE } from './constants'
import { buildGridBlocks, expandGridBlocks, type GridBlock } from './grid'
import type { GraphModel } from './model'
import {
  alignStackBlocks,
  buildStackBlocks,
  expandStackBlocks,
  type Rect,
  type StackBlock,
} from './stacking'
import type { LayoutDirection, XY } from './types'

/** Prefix of layout-only nodes and edges (never rendered). */
export const LAYOUT_EDGE_PREFIX = '__layout:'

/** ELK options for the topology tree, tuned per direction and graph size. */
export function elkOptions(direction: LayoutDirection, nodeCount: number): LayoutOptions {
  const down = direction === 'DOWN'
  return {
    'elk.algorithm': 'layered',
    'elk.direction': direction,
    'elk.layered.spacing.nodeNodeBetweenLayers': String(LAYER_GAP[direction]),
    'elk.spacing.nodeNode': down ? '28' : '18',
    'elk.layered.spacing.edgeNodeBetweenLayers': '20',
    'elk.spacing.componentComponent': '72',
    // Graph order is meaningful (servers sorted by the API): keep it stable
    // so a re-arrange does not shuffle siblings.
    'elk.layered.considerModelOrder.strategy': 'NODES_AND_EDGES',
    'elk.layered.nodePlacement.strategy': 'BRANDES_KOEPF',
    // Centre parents over their children (and lists under their server).
    'elk.layered.nodePlacement.bk.fixedAlignment': 'BALANCED',
    // Crossing minimisation dominates on big fleets; fewer sweeps keep the
    // worker under a second at 1500 nodes with a barely different result.
    'elk.layered.thoroughness': nodeCount > 600 ? '2' : nodeCount > 200 ? '4' : '7',
  }
}

/** ELK input plus what is needed to read its result back. */
export interface LayoutInput {
  graph: ElkNode
  /** Server lists laid out as single blocks (see stacking.ts). */
  blocks: StackBlock[]
  /** Wrapped server rows laid out as single blocks (see grid.ts). */
  grids: GridBlock[]
}

/** Edge options asking the node placer to keep an edge straight. */
const STRAIGHT: LayoutOptions = { 'elk.layered.priority.straightness': '20' }

/** Layout-only anchor for servers without a location (keeps them on the server row). */
const UNASSIGNED = `${LAYOUT_EDGE_PREFIX}unassigned`

/**
 * ELK input for the given visible nodes and edges, shaped as a clean tree:
 * internet → locations → servers → each server's list (one block). Servers
 * without a location hang from an invisible anchor on the location row so
 * every server shares one row; a row too long to read wraps as one grid
 * block. Uplinks are drawn but not laid out when locations exist: they
 * would only add long edges across the location row.
 */
export function toElkGraph(
  model: GraphModel,
  ids: readonly string[],
  edges: readonly TopoEdge[],
  direction: LayoutDirection,
): LayoutInput {
  const visible = new Set(ids)
  const stacks = buildStackBlocks(model, visible, direction)
  const grids = buildGridBlocks(model, visible, stacks, direction)
  const gridOf = new Map<string, string>()
  for (const grid of grids) for (const item of grid.items) gridOf.set(item.id, grid.id)
  const gridByFirst = new Map(grids.map((g) => [g.servers[0], g]))
  // Lists inside a grid are already placed there.
  const blocks = stacks.filter((block) => !gridOf.has(block.owner))
  const blockOf = new Map<string, string>()
  for (const block of blocks) for (const item of block.items) blockOf.set(item.id, block.id)
  const blockByOwner = new Map(blocks.map((b) => [b.owner, b]))
  const layoutId = (id: string) => gridOf.get(id) ?? blockOf.get(id) ?? id

  const children: ElkNode[] = []
  for (const id of ids) {
    const node = model.byId.get(id)
    const grid = gridByFirst.get(id)
    if (grid) children.push({ id: grid.id, width: grid.width, height: grid.height })
    if (!node || gridOf.has(id) || blockOf.has(id)) continue
    const size = NODE_SIZE[node.type]
    children.push({ id, width: size.width, height: size.height })
    const block = blockByOwner.get(id)
    if (block) children.push({ id: block.id, width: block.width, height: block.height })
  }

  const internet = ids.find((id) => model.byId.get(id)?.type === 'internet')
  const locations = ids.filter((id) => model.byId.get(id)?.type === 'location')
  const orphans = ids.filter((id) => {
    if (model.byId.get(id)?.type !== 'server') return false
    const parent = model.parentOf.get(id)
    return !parent || !visible.has(parent)
  })
  const anchored = internet !== undefined && locations.length > 0

  const elkEdges: ElkExtendedEdge[] = []
  const seen = new Set<string>()
  const link = (
    source: string,
    target: string,
    id = `${LAYOUT_EDGE_PREFIX}${source}->${target}`,
    layoutOptions?: LayoutOptions,
  ) => {
    const key = `${source}->${target}`
    if (source === target || seen.has(key)) return
    seen.add(key)
    elkEdges.push({ id, sources: [source], targets: [target], layoutOptions })
  }

  // A straight server → list edge means the list sits right under its server.
  for (const block of blocks) link(block.owner, block.id, undefined, STRAIGHT)
  if (anchored) {
    for (const id of locations) link(internet, id)
    if (orphans.length > 0) {
      children.push({ id: UNASSIGNED, width: 1, height: 1 })
      link(internet, UNASSIGNED)
      for (const id of orphans) link(UNASSIGNED, layoutId(id))
    }
  }
  for (const edge of edges) {
    if (!visible.has(edge.source) || !visible.has(edge.target)) continue
    if (anchored && edge.type === 'uplink') continue
    link(layoutId(edge.source), layoutId(edge.target), edge.id)
  }

  return {
    graph: {
      id: 'topology',
      layoutOptions: elkOptions(direction, children.length),
      children,
      edges: elkEdges,
    },
    blocks,
    grids,
  }
}

/**
 * Top-left positions of the laid-out nodes (rounded to whole pixels), with
 * list and grid blocks expanded into their items and layout-only nodes
 * dropped.
 */
export function fromElkResult(
  result: ElkNode,
  blocks: readonly StackBlock[] = [],
  direction: LayoutDirection = 'DOWN',
  grids: readonly GridBlock[] = [],
): Map<string, XY> {
  const rects = new Map<string, Rect>()
  for (const child of result.children ?? []) {
    if (typeof child.x !== 'number' || typeof child.y !== 'number') continue
    if (child.id.startsWith(LAYOUT_EDGE_PREFIX)) continue
    rects.set(child.id, {
      x: Math.round(child.x),
      y: Math.round(child.y),
      width: child.width ?? 0,
      height: child.height ?? 0,
    })
  }
  const aligned = alignStackBlocks(rects, blocks, direction)
  const positions = new Map<string, XY>()
  for (const [id, rect] of aligned) positions.set(id, { x: rect.x, y: rect.y })
  return expandGridBlocks(expandStackBlocks(positions, blocks, direction), grids)
}
