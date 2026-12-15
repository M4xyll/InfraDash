import type { AssetInterface } from '@/api/types'

/** Uplinks first, then physical before virtual, then interfaces that are up, then by name. */
export function sortInterfaces(list: readonly AssetInterface[]): AssetInterface[] {
  const rank = (i: AssetInterface) =>
    (i.is_uplink ? 0 : 4) + (i.is_virtual ? 2 : 0) + (i.is_up ? 0 : 1)
  return [...list].sort(
    (a, b) => rank(a) - rank(b) || a.name.localeCompare(b.name, undefined, { numeric: true }),
  )
}
