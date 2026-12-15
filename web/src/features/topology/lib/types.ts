import type { Edge, Node } from '@xyflow/react'

import type { AssetStatus, TopoEdge, TopoEdgeType, TopoNode, TopoNodeType } from '@/api/types'

/** ELK layered directions offered in the toolbar. */
export type LayoutDirection = 'DOWN' | 'RIGHT'

/** A point in flow coordinates (top-left corner of a node). */
export interface XY {
  x: number
  y: number
}

/** Read-only position table keyed by topology node id. */
export type PositionMap = ReadonlyMap<string, XY>

/** Data carried by every React Flow node of the canvas. */
export interface TopoNodeViewData extends Record<string, unknown> {
  /** Raw node from GET /topology/graph. */
  topo: TopoNode
  /** Effective status: the graph's, or a newer realtime status. */
  status: AssetStatus | null
  /** Effective agent connection (servers/VMs with an agent), else null. */
  agentOnline: boolean | null
  /** Direct containment children in the full graph. */
  childCount: number
  /** Descendants currently hidden because this node is collapsed. */
  hiddenCount: number
  collapsed: boolean
}

/** React Flow node of the topology canvas (`type` = topology node type). */
export type TopoFlowNode = Node<TopoNodeViewData, TopoNodeType>

/** Data carried by every React Flow edge of the canvas. */
export interface TopoEdgeViewData extends Record<string, unknown> {
  topo: TopoEdge
  /** Asset whose live rx/tx drives the edge (uplink target), else null. */
  liveAssetId: string | null
  /**
   * Parent → list item: distance from the item's left side to its list's
   * connector (the parent's STACK_SPINE); null for other edges.
   */
  stackGap: number | null
  /**
   * Into a server of a wrapped row beyond its first lane: offset of the
   * gutter the connector runs down, from the server's centre (grid.ts).
   */
  gutter: number | null
}

/** React Flow edge of the topology canvas (`type` = topology edge type). */
export type TopoFlowEdge = Edge<TopoEdgeViewData, TopoEdgeType>

/** Newer status received over the realtime socket. */
export interface StatusOverride {
  status: AssetStatus
  /** Epoch ms of the event: ignored once the graph is newer. */
  at: number
}

/** Newer agent connection state received over the realtime socket. */
export interface AgentOverride {
  online: boolean
  at: number
}
