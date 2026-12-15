import { useMemo } from 'react'

import { useSubnetTreeData, type SubnetFilters } from '../api'
import { v4Capacity, type V4Capacity } from '../lib/v4Capacity'

/** Every subnet: shares the cache entry of the unfiltered subnet tree. */
const ALL_SUBNETS: SubnetFilters = {}

/**
 * Usable IPv4 capacity of the inventory (same numbers as the dashboard).
 * `/ipam/summary` lacks the usable size, so it is summed from the subnets;
 * null while loading, on error, or when the list was cut short by the
 * safety cap (a partial sum would be a wrong total).
 */
export function useV4Capacity(): { capacity: V4Capacity | null; isPending: boolean } {
  const tree = useSubnetTreeData(ALL_SUBNETS)
  const capacity = useMemo(() => {
    const data = tree.data
    if (!data || data.items.length < data.total) return null
    return v4Capacity(data.items)
  }, [tree.data])
  return { capacity, isPending: tree.isPending }
}
