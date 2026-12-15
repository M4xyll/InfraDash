import { useMemo } from 'react'

import type { Overview } from '@/api/types'

import { useUnlistedCounts } from '../api'
import { composeByKind, unlistedLookups, type KindComposition } from '../lib/composition'

const NO_LOOKUPS: never[] = []

/**
 * Servers / VMs / containers × status for the overview. Exact when the
 * overview settles it or the caller may count assets; otherwise flagged as
 * estimated per kind.
 */
export function useComposition(overview: Overview | undefined): KindComposition[] | null {
  const lookups = useMemo(
    () => (overview ? unlistedLookups(overview.assets, overview.problems) : NO_LOOKUPS),
    [overview],
  )
  const exact = useUnlistedCounts(lookups)
  return useMemo(
    () => (overview ? composeByKind(overview.assets, overview.problems, exact) : null),
    [overview, exact],
  )
}
