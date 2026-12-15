import { Position } from '@xyflow/react'

import type { AssetStatus, TopoEdge, TopoNode } from '@/api/types'

import type { VisibleSubset } from './collapse'
import { NODE_SIZE, STACK_HANDLE, STACK_SPINE } from './constants'
import { gridSlotsOf, gutterOffset } from './grid'
import { assetIdOf, type GraphModel } from './model'
import type {
  AgentOverride,
  LayoutDirection,
  PositionMap,
  StatusOverride,
  TopoFlowEdge,
  TopoFlowNode,
} from './types'

/** Inputs of the graph → React Flow transformation. */
export interface BuildOptions {
  direction: LayoutDirection
  collapsed: ReadonlySet<string>
  positions: PositionMap
  /** Realtime statuses by node id. */
  statusOverrides?: ReadonlyMap<string, StatusOverride>
  /** Realtime agent connection by asset id. */
  agentOverrides?: ReadonlyMap<string, AgentOverride>
  /** Search matches (get the `topo-match` class). */
  matches?: ReadonlySet<string>
  /** Nodes that just appeared (get the `topo-fresh` class: fade-in). */
  fresh?: ReadonlySet<string>
  /** Previous nodes/edges by id: unchanged ones are reused as-is (same reference). */
  previousNodes?: ReadonlyMap<string, TopoFlowNode>
  previousEdges?: ReadonlyMap<string, TopoFlowEdge>
}

/** React Flow elements plus the visible nodes that still need a position. */
export interface FlowElements {
  nodes: TopoFlowNode[]
  edges: TopoFlowEdge[]
  /** Visible node ids without a known position (an ELK pass places them). */
  missing: string[]
}

const NO_OVERRIDES = new Map<string, never>()
const NO_MATCHES = new Set<string>()

/** Handle sides for a layout direction. */
export function handlePositions(direction: LayoutDirection): {
  source: Position
  target: Position
} {
  return direction === 'RIGHT'
    ? { source: Position.Right, target: Position.Left }
    : { source: Position.Bottom, target: Position.Top }
}

/** Status shown for a node: a realtime status wins only when newer than the graph. */
export function effectiveStatus(
  topo: TopoNode,
  override: StatusOverride | undefined,
  generatedAt: number,
): AssetStatus | null {
  if (override && override.at >= generatedAt) return override.status
  return topo.status
}

/** Agent connection shown for a node (null when the node has no agent data). */
export function effectiveAgent(
  topo: TopoNode,
  override: AgentOverride | undefined,
  generatedAt: number,
): boolean | null {
  if (override && override.at >= generatedAt) return override.online
  return topo.data.agent_online ?? null
}

/**
 * Transforms the visible part of the graph into React Flow nodes and edges.
 * Nodes keep their previous object when nothing they render changed, so
 * React Flow only re-renders what actually moved or changed. Pure.
 */
export function buildFlowElements(
  model: GraphModel,
  subset: VisibleSubset,
  options: BuildOptions,
): FlowElements {
  const sides = handlePositions(options.direction)
  const statusOverrides = options.statusOverrides ?? NO_OVERRIDES
  const agentOverrides = options.agentOverrides ?? NO_OVERRIDES
  const matches = options.matches ?? NO_MATCHES
  const fresh = options.fresh ?? NO_MATCHES

  const nodes: TopoFlowNode[] = []
  const missing: string[] = []
  const rendered = new Set<string>()

  for (const id of subset.order) {
    const topo = model.byId.get(id)
    if (!topo) continue
    const position = options.positions.get(id)
    if (!position) {
      missing.push(id)
      continue
    }
    rendered.add(id)
    const assetId = assetIdOf(topo)
    const next = {
      topo,
      position,
      // List items are reached from the side, by their server's connector.
      target: model.stackOwner.has(id) ? Position.Left : sides.target,
      status: effectiveStatus(topo, statusOverrides.get(id), model.generatedAt),
      agentOnline: effectiveAgent(
        topo,
        assetId ? agentOverrides.get(assetId) : undefined,
        model.generatedAt,
      ),
      childCount: model.childrenOf.get(id)?.length ?? 0,
      hiddenCount: subset.hiddenCounts.get(id) ?? 0,
      collapsed: options.collapsed.has(id),
      className: nodeClass(matches.has(id), fresh.has(id)),
    }
    const previous = options.previousNodes?.get(id)
    nodes.push(
      previous && sameNode(previous, next, sides.source)
        ? previous
        : makeNode(previous, next, sides),
    )
  }

  const edges: TopoFlowEdge[] = []
  const slots = gridSlotsOf(model, subset, options.direction)
  for (const edge of subset.edges) {
    if (!rendered.has(edge.source) || !rendered.has(edge.target)) continue
    const handle = stackHandleOf(model, edge, options.direction)
    const gutter = gutterOffset(edge, slots, options.direction)
    const previous = options.previousEdges?.get(edge.id)
    edges.push(
      previous?.data?.topo === edge &&
        (previous.sourceHandle ?? null) === handle &&
        previous.data.gutter === gutter
        ? previous
        : makeEdge(model, edge, handle, gutter),
    )
  }
  return { nodes, edges, missing }
}

/**
 * Source handle of an edge into a list item: the parent's connector
 * (bottom-left) when the item hangs below it, i.e. always top-down and for
 * nested items (containers under a VM). Left to right, a server reaches its
 * list with its regular side handle. Null: the default handle.
 */
export function stackHandleOf(
  model: GraphModel,
  edge: TopoEdge,
  direction: LayoutDirection,
): string | null {
  if (!model.stackOwner.has(edge.target)) return null
  if (model.parentOf.get(edge.target) !== edge.source) return null
  return direction === 'DOWN' || model.stackOwner.has(edge.source) ? STACK_HANDLE : null
}

function nodeClass(match: boolean, fresh: boolean): string | undefined {
  if (match && fresh) return 'topo-match topo-fresh'
  if (match) return 'topo-match'
  return fresh ? 'topo-fresh' : undefined
}

interface NodeInputs {
  topo: TopoNode
  position: { x: number; y: number }
  target: Position
  status: AssetStatus | null
  agentOnline: boolean | null
  childCount: number
  hiddenCount: number
  collapsed: boolean
  className: string | undefined
}

function sameNode(previous: TopoFlowNode, next: NodeInputs, source: Position): boolean {
  const data = previous.data
  return (
    data.topo === next.topo &&
    previous.position === next.position &&
    previous.sourcePosition === source &&
    previous.targetPosition === next.target &&
    previous.className === next.className &&
    data.status === next.status &&
    data.agentOnline === next.agentOnline &&
    data.childCount === next.childCount &&
    data.hiddenCount === next.hiddenCount &&
    data.collapsed === next.collapsed
  )
}

function makeNode(
  previous: TopoFlowNode | undefined,
  next: NodeInputs,
  sides: { source: Position; target: Position },
): TopoFlowNode {
  const size = NODE_SIZE[next.topo.type]
  return {
    // Keeps React Flow's own fields (selected, measured, dragging...).
    ...previous,
    id: next.topo.id,
    type: next.topo.type,
    position: next.position,
    width: size.width,
    height: size.height,
    sourcePosition: sides.source,
    targetPosition: next.target,
    className: next.className,
    data: {
      topo: next.topo,
      status: next.status,
      agentOnline: next.agentOnline,
      childCount: next.childCount,
      hiddenCount: next.hiddenCount,
      collapsed: next.collapsed,
    },
  }
}

function makeEdge(
  model: GraphModel,
  edge: TopoEdge,
  handle: string | null,
  gutter: number | null,
): TopoFlowEdge {
  const target = model.byId.get(edge.target)
  return {
    id: edge.id,
    source: edge.source,
    target: edge.target,
    sourceHandle: handle,
    type: edge.type,
    // Hundreds of edges as tab stops would bury the nodes; edges are visual.
    focusable: false,
    selectable: false,
    data: {
      topo: edge,
      liveAssetId: edge.type === 'uplink' && target ? assetIdOf(target) : null,
      stackGap:
        handle === null
          ? null
          : (STACK_SPINE[model.byId.get(edge.source)?.type ?? 'server'] ?? null),
      gutter,
    },
  }
}
