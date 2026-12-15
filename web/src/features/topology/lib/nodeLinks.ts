import type { TopoNode } from '@/api/types'

/** SPA page that shows a node in detail (docs/api.md §10), or null. */
export function detailPathOf(node: TopoNode): string | null {
  if (!node.ref_id) return null
  switch (node.type) {
    case 'server':
    case 'vm':
    case 'container':
      return `/assets/${node.ref_id}`
    case 'storage_pool':
      return `/storage/pools/${node.ref_id}`
    case 'backup_target':
      return '/backups'
    case 'location':
      return '/locations'
    case 'internet':
      return null
  }
}

/** Percentage of memory in use from a live sample, else the graph's value. */
export function memoryPct(
  live: { mem_used: number | null; mem_total: number | null } | null,
  fallback: number | undefined,
): number | null {
  if (live && live.mem_used !== null && live.mem_total) {
    return (live.mem_used / live.mem_total) * 100
  }
  return fallback ?? null
}
