import { useMemo } from 'react'

import type { Overview } from '@/api/types'

import { summarizeFleet, type FleetSummary } from '../lib/fleet'

/** Headline counts of the overview's assets (null while loading). */
export function useFleetSummary(overview: Overview | undefined): FleetSummary | null {
  const assets = overview?.assets
  return useMemo(() => (assets ? summarizeFleet(assets.by_status, assets.total) : null), [assets])
}
