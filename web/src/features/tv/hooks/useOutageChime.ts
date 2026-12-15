import { useEffect, useRef } from 'react'

import type { OverviewProblem } from '@/api/types'

import { downIds, newOutages } from '../lib/outages'
import { useChime, type ChimeState } from './useChime'

/**
 * Rings once whenever an asset goes down (opt-in with `?sound=1`). The first
 * snapshot only primes the memory, so opening the view mid-outage is silent.
 */
export function useOutageChime(
  problems: readonly OverviewProblem[] | undefined,
  enabled: boolean,
): ChimeState {
  const { state, ring } = useChime(enabled)
  const known = useRef<Set<string> | null>(null)
  useEffect(() => {
    if (!problems) return
    const fresh = newOutages(known.current, problems)
    known.current = downIds(problems)
    if (enabled && fresh.length > 0) ring()
  }, [problems, enabled, ring])
  return state
}
