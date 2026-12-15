import type { TopoNode } from '@/api/types'

/**
 * Nodes matching a free-text query, best first: exact label, then label
 * prefix, then any other field (label, sublabel, IP, subtype, tags). Every
 * whitespace-separated term must match. Pure.
 */
export function searchNodes(nodes: readonly TopoNode[], query: string, limit = 500): string[] {
  const terms = query.trim().toLowerCase().split(/\s+/).filter(Boolean)
  if (terms.length === 0) return []
  const whole = terms.join(' ')

  const scored: { id: string; score: number; index: number }[] = []
  nodes.forEach((node, index) => {
    const label = node.label.toLowerCase()
    const haystack = [
      label,
      node.sublabel.toLowerCase(),
      node.data.primary_ip?.toLowerCase() ?? '',
      node.data.subtype?.toLowerCase() ?? '',
      ...(node.data.tags ?? []).map((t) => t.toLowerCase()),
    ].join('\n')
    if (!terms.every((term) => haystack.includes(term))) return
    const score = label === whole ? 0 : label.startsWith(whole) ? 1 : label.includes(whole) ? 2 : 3
    scored.push({ id: node.id, score, index })
  })

  scored.sort((a, b) => a.score - b.score || a.index - b.index)
  return scored.slice(0, limit).map((s) => s.id)
}
