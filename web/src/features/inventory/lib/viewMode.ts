import type { AssetKind } from '@/api/types'

/** Presentations of an asset list. */
export type ListView = 'table' | 'cards' | 'tree'

/** Views offered per kind: the location tree only makes sense from the servers' level. */
export const VIEWS_BY_KIND: Record<AssetKind, readonly ListView[]> = {
  server: ['table', 'cards', 'tree'],
  vm: ['table', 'cards'],
  container: ['table', 'cards'],
}

/** Narrows a stored/URL value to a view available for `kind` (default table). */
export function parseView(value: string | null | undefined, kind: AssetKind): ListView {
  const views = VIEWS_BY_KIND[kind]
  return (views as readonly string[]).includes(value ?? '') ? (value as ListView) : 'table'
}

/** localStorage key remembering the last view of a kind. */
export function viewStorageKey(kind: AssetKind): string {
  return `inventory.view.${kind}`
}
