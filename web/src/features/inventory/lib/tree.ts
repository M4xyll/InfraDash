import type { AssetStatus, AssetTree, Location, TreeNode } from '@/api/types'

/** A top-level group of the tree: a location, or the assets without one. */
export interface TreeGroup {
  /** Stable key: `loc:<id>` or `loc:none`. */
  key: string
  /** null for the "unassigned" group. */
  location: Location | null
  nodes: TreeNode[]
}

/** A visible line of the flattened tree. */
export type TreeRow =
  | {
      type: 'group'
      key: string
      depth: 0
      group: TreeGroup
      /** Number of assets in the group (all levels). */
      total: number
      counts: Record<AssetStatus, number>
      expandable: boolean
      expanded: boolean
    }
  | {
      type: 'asset'
      key: string
      depth: number
      node: TreeNode
      expandable: boolean
      expanded: boolean
    }

export interface TreeFilter {
  /** Case-insensitive substring of the name. */
  q: string
  status: AssetStatus | null
}

/** Key of the "no location" group. */
export const UNASSIGNED_KEY = 'loc:none'

/** Location groups sorted by name, then the unassigned group (when not empty). */
export function treeGroups(tree: AssetTree): TreeGroup[] {
  const groups: TreeGroup[] = [...tree.locations]
    .sort((a, b) => a.location.name.localeCompare(b.location.name))
    .map((entry) => ({
      key: `loc:${entry.location.id}`,
      location: entry.location,
      nodes: entry.assets,
    }))
  if (tree.unassigned.length > 0) {
    groups.push({ key: UNASSIGNED_KEY, location: null, nodes: tree.unassigned })
  }
  return groups
}

/** True when the filter has no effect. */
export function isEmptyFilter(filter: TreeFilter): boolean {
  return filter.q.trim() === '' && filter.status === null
}

/** True when the node itself satisfies the filter. */
export function nodeMatches(node: TreeNode, filter: TreeFilter): boolean {
  const q = filter.q.trim().toLowerCase()
  if (q && !node.name.toLowerCase().includes(q)) return false
  if (filter.status && node.status !== filter.status) return false
  return true
}

/**
 * Keeps nodes that match with their whole subtree (finding a server shows
 * its guests), and the ancestors of deeper matches so every match stays
 * reachable from its location. Untouched branches keep their identity.
 */
export function filterNodes(nodes: readonly TreeNode[], filter: TreeFilter): TreeNode[] {
  if (isEmptyFilter(filter)) return [...nodes]
  const out: TreeNode[] = []
  for (const node of nodes) {
    if (nodeMatches(node, filter)) {
      out.push(node)
      continue
    }
    const children = filterNodes(node.children, filter)
    if (children.length > 0) out.push({ ...node, children })
  }
  return out
}

/** Applies the filter to every group, dropping groups left empty. */
export function filterGroups(groups: readonly TreeGroup[], filter: TreeFilter): TreeGroup[] {
  if (isEmptyFilter(filter)) return [...groups]
  return groups
    .map((g) => ({ ...g, nodes: filterNodes(g.nodes, filter) }))
    .filter((g) => g.nodes.length > 0)
}

/** Number of nodes in the forest (all levels). */
export function countNodes(nodes: readonly TreeNode[]): number {
  let total = 0
  for (const node of nodes) total += 1 + countNodes(node.children)
  return total
}

/** Assets per status in the forest (all levels). */
export function statusCounts(nodes: readonly TreeNode[]): Record<AssetStatus, number> {
  const counts: Record<AssetStatus, number> = {
    up: 0,
    down: 0,
    degraded: 0,
    unknown: 0,
    maintenance: 0,
    monitoring_off: 0,
  }
  const walk = (list: readonly TreeNode[]) => {
    for (const node of list) {
      counts[node.status] += 1
      walk(node.children)
    }
  }
  walk(nodes)
  return counts
}

/**
 * Visible rows in display order. Groups and nodes are expanded when their
 * key is in `expanded`, or always when `expandAll` (e.g. while filtering).
 */
export function flattenTree(
  groups: readonly TreeGroup[],
  expanded: ReadonlySet<string>,
  expandAll = false,
): TreeRow[] {
  const rows: TreeRow[] = []
  const walk = (nodes: readonly TreeNode[], depth: number) => {
    for (const node of nodes) {
      const expandable = node.children.length > 0
      const open = expandable && (expandAll || expanded.has(node.id))
      rows.push({ type: 'asset', key: node.id, depth, node, expandable, expanded: open })
      if (open) walk(node.children, depth + 1)
    }
  }
  for (const group of groups) {
    const expandable = group.nodes.length > 0
    const open = expandable && (expandAll || expanded.has(group.key))
    rows.push({
      type: 'group',
      key: group.key,
      depth: 0,
      group,
      total: countNodes(group.nodes),
      counts: statusCounts(group.nodes),
      expandable,
      expanded: open,
    })
    if (open) walk(group.nodes, 1)
  }
  return rows
}

/** Every expandable key (groups and nodes with children): "expand all". */
export function expandableKeys(groups: readonly TreeGroup[]): string[] {
  const keys: string[] = []
  const walk = (nodes: readonly TreeNode[]) => {
    for (const node of nodes) {
      if (node.children.length > 0) {
        keys.push(node.id)
        walk(node.children)
      }
    }
  }
  for (const group of groups) {
    if (group.nodes.length > 0) keys.push(group.key)
    walk(group.nodes)
  }
  return keys
}

/** Index of the row's parent (nearest previous row with a lower depth), or -1. */
export function parentRowIndex(rows: readonly TreeRow[], index: number): number {
  const row = rows[index]
  if (!row || row.depth === 0) return -1
  for (let i = index - 1; i >= 0; i--) {
    const candidate = rows[i]
    if (candidate && candidate.depth < row.depth) return i
  }
  return -1
}
