import type { EnergyNamedRef, EnergyTariff } from '@/api/types'

/** Tariffs of one scope: the default tariff, or one location. */
export interface TariffGroup {
  /** 'default' or the location id. */
  key: string
  /** null = default tariff (servers without a location tariff). */
  location: EnergyNamedRef | null
  /** Newest `effective_from` first. */
  tariffs: EnergyTariff[]
  /** The tariff in effect today, if any. */
  current: EnergyTariff | null
}

export const DEFAULT_GROUP_KEY = 'default'

/**
 * Groups tariffs by scope: the default tariff first, then locations by
 * name, each newest first. The API already returns that order; grouping is
 * still done here so cache updates cannot scramble it.
 */
export function groupTariffs(tariffs: readonly EnergyTariff[]): TariffGroup[] {
  const groups = new Map<string, TariffGroup>()
  for (const t of tariffs) {
    const key = t.location?.id ?? DEFAULT_GROUP_KEY
    let group = groups.get(key)
    if (!group) {
      group = { key, location: t.location, tariffs: [], current: null }
      groups.set(key, group)
    }
    group.tariffs.push(t)
  }
  const list = [...groups.values()]
  for (const g of list) {
    g.tariffs.sort((a, b) =>
      a.effective_from === b.effective_from
        ? b.created_at.localeCompare(a.created_at)
        : b.effective_from.localeCompare(a.effective_from),
    )
    g.current = g.tariffs.find((t) => t.current) ?? null
  }
  return list.sort((a, b) => {
    if (a.location === null) return -1
    if (b.location === null) return 1
    return a.location.name.localeCompare(b.location.name, undefined, { sensitivity: 'base' })
  })
}

export type TariffPeriod = 'current' | 'upcoming' | 'past'

/** Whether a tariff is in effect, starts later, or was replaced (`today` is UTC). */
export function tariffPeriod(tariff: EnergyTariff, today: string): TariffPeriod {
  if (tariff.current) return 'current'
  return tariff.effective_from > today ? 'upcoming' : 'past'
}
