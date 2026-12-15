import type { TopoEdge } from '@/api/types'

import { COLLAPSIBLE_TYPES } from './constants'
import { descendantsOf, type GraphModel } from './model'

/** What remains on the canvas once collapsed subtrees are folded away. */
export interface VisibleSubset {
  /** Visible node ids, in graph order. */
  order: readonly string[]
  ids: ReadonlySet<string>
  /** For each visible collapsed node: how many descendants it hides. */
  hiddenCounts: ReadonlyMap<string, number>
  /** Edges whose two ends are visible. */
  edges: readonly TopoEdge[]
}

/**
 * Hides every descendant of a collapsed node (through the containment
 * tree). A collapsed node inside an already-hidden subtree hides nothing
 * more and reports no count. Pure.
 */
export function filterCollapsed(model: GraphModel, collapsed: ReadonlySet<string>): VisibleSubset {
  const hidden = new Map<string, boolean>()
  const isHidden = (id: string): boolean => {
    const cached = hidden.get(id)
    if (cached !== undefined) return cached
    // Walk up iteratively; deep trees must not blow the stack.
    const chain: string[] = []
    let current: string | null = id
    let result = false
    while (current) {
      const known = hidden.get(current)
      if (known !== undefined) {
        result = known
        break
      }
      chain.push(current)
      const parent: string | null = model.parentOf.get(current) ?? null
      if (parent && collapsed.has(parent)) {
        result = true
        break
      }
      current = parent
    }
    // Every node of the walked chain shares the answer of its top-most ancestor.
    for (const node of chain) hidden.set(node, result)
    return result
  }

  const order: string[] = []
  for (const node of model.nodes) if (!isHidden(node.id)) order.push(node.id)
  const ids = new Set(order)

  const hiddenCounts = new Map<string, number>()
  for (const id of collapsed) {
    if (!ids.has(id)) continue
    const count = descendantsOf(model, id).length
    if (count > 0) hiddenCounts.set(id, count)
  }

  const edges = model.edges.filter((e) => ids.has(e.source) && ids.has(e.target))
  return { order, ids, hiddenCounts, edges }
}

/** True when the node can be folded (collapsible type with children). */
export function isCollapsible(model: GraphModel, id: string): boolean {
  const node = model.byId.get(id)
  if (!node || !COLLAPSIBLE_TYPES.has(node.type)) return false
  return (model.childrenOf.get(id)?.length ?? 0) > 0
}

/** Returns a new set with `id` toggled. */
export function toggleCollapsed(collapsed: ReadonlySet<string>, id: string): Set<string> {
  const next = new Set(collapsed)
  if (next.has(id)) next.delete(id)
  else next.add(id)
  return next
}

/**
 * Collapsed ids worth persisting: still present and still foldable. Ids of
 * nodes missing from a filtered graph (another location) are kept so a
 * layout saved from a filtered view does not lose them.
 */
export function persistableCollapsed(
  model: GraphModel | null,
  collapsed: ReadonlySet<string>,
): string[] {
  return [...collapsed].filter((id) => !model?.byId.has(id) || isCollapsible(model, id)).sort()
}
