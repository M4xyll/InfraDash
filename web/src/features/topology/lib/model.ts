import type { TopoEdge, TopoEdgeType, TopoNode, TopologyGraph } from '@/api/types'

import { STACKABLE_TYPES } from './constants'

/** Edge types that express containment (they define the collapsible tree). */
export const CONTAINMENT_EDGES: ReadonlySet<TopoEdgeType> = new Set(['contains', 'hosts'])

/**
 * Normalised, indexed view of GET /topology/graph. Built once per response
 * so every later step (collapse, layout, rendering) works on lookups instead
 * of scanning arrays.
 */
export interface GraphModel {
  nodes: readonly TopoNode[]
  byId: ReadonlyMap<string, TopoNode>
  /** Edges whose two ends exist (dangling and duplicate edges are dropped). */
  edges: readonly TopoEdge[]
  /** Containment parent of each node (null for roots). */
  parentOf: ReadonlyMap<string, string | null>
  /** Containment children of each node, in graph order. */
  childrenOf: ReadonlyMap<string, readonly string[]>
  /**
   * Server listing each stacked node (VMs, containers, pools below a
   * server, directly or through a VM). Nodes absent from it are laid out
   * as tree nodes of their own.
   */
  stackOwner: ReadonlyMap<string, string>
  /** `generated_at` in epoch ms (realtime events older than this are stale). */
  generatedAt: number
}

/**
 * Builds the indexed model of a topology graph. Pure.
 *
 * With `previous`, nodes and edges that did not change keep their previous
 * object: every refetch parses brand new JSON, and identity is what lets
 * the canvas skip re-rendering the (usually many) untouched nodes.
 */
export function buildModel(graph: TopologyGraph, previous?: GraphModel | null): GraphModel {
  const byId = new Map<string, TopoNode>()
  for (const node of graph.nodes) {
    if (byId.has(node.id)) continue
    const old = previous?.byId.get(node.id)
    byId.set(node.id, old && sameTopoNode(old, node) ? old : node)
  }
  const nodes = [...byId.values()]

  const oldEdges = previous ? new Map(previous.edges.map((e) => [e.id, e])) : null
  const edges: TopoEdge[] = []
  const edgeIds = new Set<string>()
  for (const edge of graph.edges) {
    if (edgeIds.has(edge.id) || edge.source === edge.target) continue
    if (!byId.has(edge.source) || !byId.has(edge.target)) continue
    edgeIds.add(edge.id)
    const old = oldEdges?.get(edge.id)
    edges.push(old && sameTopoEdge(old, edge) ? old : edge)
  }

  const parentOf = resolveParents(nodes, byId, edges)
  const childrenOf = new Map<string, string[]>()
  for (const node of nodes) {
    const parent = parentOf.get(node.id)
    if (!parent) continue
    const list = childrenOf.get(parent)
    if (list) list.push(node.id)
    else childrenOf.set(parent, [node.id])
  }

  const generatedAt = Date.parse(graph.generated_at)
  return {
    nodes,
    byId,
    edges,
    parentOf,
    childrenOf,
    stackOwner: resolveStackOwners(nodes, byId, parentOf),
    generatedAt: Number.isFinite(generatedAt) ? generatedAt : 0,
  }
}

/** Walks up through stackable ancestors; the first server above them owns the list. */
function resolveStackOwners(
  nodes: readonly TopoNode[],
  byId: ReadonlyMap<string, TopoNode>,
  parentOf: ReadonlyMap<string, string | null>,
): Map<string, string> {
  const owners = new Map<string, string>()
  for (const node of nodes) {
    if (!STACKABLE_TYPES.has(node.type)) continue
    let parent = parentOf.get(node.id) ?? null
    // parentOf is acyclic (resolveParents), so this walk terminates.
    while (parent) {
      const type = byId.get(parent)?.type
      if (type === 'server') owners.set(node.id, parent)
      if (!type || !STACKABLE_TYPES.has(type)) break
      parent = parentOf.get(parent) ?? null
    }
  }
  return owners
}

/** Field-by-field equality of two graph nodes (data values are scalars or string arrays). */
export function sameTopoNode(a: TopoNode, b: TopoNode): boolean {
  return (
    a.id === b.id &&
    a.type === b.type &&
    a.ref_id === b.ref_id &&
    a.label === b.label &&
    a.sublabel === b.sublabel &&
    a.status === b.status &&
    a.parent === b.parent &&
    sameRecord(a.data, b.data)
  )
}

/** Field-by-field equality of two graph edges. */
export function sameTopoEdge(a: TopoEdge, b: TopoEdge): boolean {
  return (
    a.id === b.id &&
    a.source === b.source &&
    a.target === b.target &&
    a.type === b.type &&
    sameRecord(a.data, b.data)
  )
}

function sameRecord(a: object | null, b: object | null): boolean {
  if (a === b) return true
  // Absent and null mean the same thing ("no value") in the graph payload.
  const left = Object.entries(a ?? {}).filter(([, v]) => !isNil(v))
  const right = new Map(Object.entries(b ?? {}).filter(([, v]) => !isNil(v)))
  if (left.length !== right.size) return false
  return left.every(([key, value]) => sameValue(value, right.get(key)))
}

function sameValue(a: unknown, b: unknown): boolean {
  if (a === b) return true
  if (!Array.isArray(a) || !Array.isArray(b) || a.length !== b.length) return false
  return a.every((item, i) => item === b[i])
}

function isNil(value: unknown): boolean {
  return value === null || value === undefined
}

/**
 * The `parent` field is authoritative; containment edges fill the gaps for
 * nodes that only declare their parent through an edge. Cycles (which a
 * consistent server never sends) are cut so tree walks always terminate.
 */
function resolveParents(
  nodes: readonly TopoNode[],
  byId: ReadonlyMap<string, TopoNode>,
  edges: readonly TopoEdge[],
): Map<string, string | null> {
  const fromEdges = new Map<string, string>()
  for (const edge of edges) {
    if (CONTAINMENT_EDGES.has(edge.type) && !fromEdges.has(edge.target)) {
      fromEdges.set(edge.target, edge.source)
    }
  }

  const parentOf = new Map<string, string | null>()
  for (const node of nodes) {
    const declared = node.parent && node.parent !== node.id && byId.has(node.parent)
    parentOf.set(node.id, declared ? node.parent : (fromEdges.get(node.id) ?? null))
  }

  for (const node of nodes) {
    const seen = new Set<string>([node.id])
    let current = node.id
    for (;;) {
      const parent = parentOf.get(current)
      if (!parent) break
      if (seen.has(parent)) {
        parentOf.set(current, null)
        break
      }
      seen.add(parent)
      current = parent
    }
  }
  return parentOf
}

/** Ids of every descendant of `id` (depth-first, graph order). */
export function descendantsOf(model: GraphModel, id: string): string[] {
  const out: string[] = []
  const stack = [...(model.childrenOf.get(id) ?? [])].reverse()
  while (stack.length > 0) {
    const next = stack.pop()
    if (next === undefined) break
    out.push(next)
    const children = model.childrenOf.get(next)
    if (children) for (let i = children.length - 1; i >= 0; i--) stack.push(children[i] as string)
  }
  return out
}

/** Asset id of a node backed by an asset ("server:<uuid>" → uuid), else null. */
export function assetIdOf(node: TopoNode): string | null {
  if (node.type !== 'server' && node.type !== 'vm' && node.type !== 'container') return null
  return node.ref_id
}

/** Canvas node id of an asset as built by the server ("<kind>:<uuid>"). */
export function nodeIdForAsset(kind: string, assetId: string): string {
  return `${kind}:${assetId}`
}
