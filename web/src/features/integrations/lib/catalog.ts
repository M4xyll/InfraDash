import type { Integration, IntegrationType } from '@/api/types'

/** Display order of known categories; unknown future categories follow. */
export const CATEGORY_ORDER: readonly string[] = ['hypervisor', 'ddos']

/** Types of one category, in server order. */
export interface CategoryGroup {
  category: string
  types: IntegrationType[]
}

/**
 * Groups the catalogue by category: known categories first (fixed order),
 * then unknown ones alphabetically, so a new backend category still shows.
 */
export function groupByCategory(types: readonly IntegrationType[]): CategoryGroup[] {
  const groups = new Map<string, IntegrationType[]>()
  for (const type of types) {
    const list = groups.get(type.category) ?? []
    list.push(type)
    groups.set(type.category, list)
  }
  const rank = (c: string) => {
    const i = CATEGORY_ORDER.indexOf(c)
    return i === -1 ? CATEGORY_ORDER.length : i
  }
  return [...groups.entries()]
    .sort(([a], [b]) => rank(a) - rank(b) || a.localeCompare(b))
    .map(([category, list]) => ({ category, types: list }))
}

/** Number of configured integrations per type. */
export function countByType(integrations: readonly Integration[]): Record<string, number> {
  const counts: Record<string, number> = {}
  for (const i of integrations) counts[i.type] = (counts[i.type] ?? 0) + 1
  return counts
}

/** Kind of visual used for a type (icons are chosen by the UI). */
export type TypeVisual = 'proxmox' | 'webhook' | 'http' | 'ovh' | 'hypervisor' | 'ddos'

/** Picks the visual of a type from its identifier, falling back to its category. */
export function typeVisual(type: Pick<IntegrationType, 'type' | 'category'>): TypeVisual {
  const id = type.type
  if (id.includes('proxmox')) return 'proxmox'
  if (id.includes('webhook')) return 'webhook'
  if (id.includes('ovh')) return 'ovh'
  if (id.includes('http')) return 'http'
  return type.category === 'hypervisor' ? 'hypervisor' : 'ddos'
}
