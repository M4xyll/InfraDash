/**
 * Subnet hierarchy for the tree-table. The server sends a flat list where
 * each subnet points at its smallest strictly containing subnet
 * (`parent_subnet_id`); filtered lists may omit a parent, in which case the
 * child is shown as a root so it never disappears.
 */
import type { Subnet } from '@/api/types'
import { compareIPs } from '@/lib/ip'

/** A subnet and its direct children, sorted by address. */
export interface SubnetTreeNode {
  subnet: Subnet
  children: SubnetTreeNode[]
}

/** One visible line of the tree-table. */
export interface SubnetTreeRow {
  subnet: Subnet
  depth: number
  /** Direct children count (0 = leaf). */
  childCount: number
  expanded: boolean
}

const byCidr = (a: SubnetTreeNode, b: SubnetTreeNode) => compareIPs(a.subnet.cidr, b.subnet.cidr)

/** Builds the forest from a flat list (missing parents → roots). */
export function buildSubnetTree(subnets: readonly Subnet[]): SubnetTreeNode[] {
  const nodes = new Map<string, SubnetTreeNode>()
  for (const subnet of subnets) nodes.set(subnet.id, { subnet, children: [] })

  const roots: SubnetTreeNode[] = []
  for (const node of nodes.values()) {
    const parentId = node.subnet.parent_subnet_id
    const parent = parentId && parentId !== node.subnet.id ? nodes.get(parentId) : undefined
    if (parent && !isAncestor(node, parent, nodes)) parent.children.push(node)
    else roots.push(node)
  }
  const sortDeep = (list: SubnetTreeNode[]) => {
    list.sort(byCidr)
    list.forEach((n) => sortDeep(n.children))
  }
  sortDeep(roots)
  return roots
}

/** Defensive cycle check: true when `node` is already above `candidate`. */
function isAncestor(
  node: SubnetTreeNode,
  candidate: SubnetTreeNode,
  nodes: ReadonlyMap<string, SubnetTreeNode>,
): boolean {
  const seen = new Set<string>()
  let current: SubnetTreeNode | undefined = candidate
  while (current) {
    if (current === node) return true
    if (seen.has(current.subnet.id)) return true
    seen.add(current.subnet.id)
    const parentId: string | null = current.subnet.parent_subnet_id
    current = parentId ? nodes.get(parentId) : undefined
  }
  return false
}

/**
 * Depth-first visible rows. Everything is expanded except the ids in
 * `collapsed`, so a new subnet always shows up under its parent.
 */
export function flattenSubnetTree(
  roots: readonly SubnetTreeNode[],
  collapsed: ReadonlySet<string>,
): SubnetTreeRow[] {
  const rows: SubnetTreeRow[] = []
  const walk = (list: readonly SubnetTreeNode[], depth: number) => {
    for (const node of list) {
      const expanded = !collapsed.has(node.subnet.id)
      rows.push({ subnet: node.subnet, depth, childCount: node.children.length, expanded })
      if (expanded && node.children.length > 0) walk(node.children, depth + 1)
    }
  }
  walk(roots, 0)
  return rows
}

/** Ids of every node that has children (used by "Collapse all"). */
export function parentIds(roots: readonly SubnetTreeNode[]): Set<string> {
  const ids = new Set<string>()
  const walk = (list: readonly SubnetTreeNode[]) => {
    for (const node of list) {
      if (node.children.length > 0) {
        ids.add(node.subnet.id)
        walk(node.children)
      }
    }
  }
  walk(roots)
  return ids
}
