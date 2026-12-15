import { useState } from 'react'

import { useInterval } from '@/lib/hooks/useInterval'

import { pageAt } from '../lib/paging'

/**
 * Index of the page to show, advancing every `intervalMs` while there is more
 * than one page. Shrinking lists wrap back instead of showing an empty page.
 */
export function useRotation(pages: number, intervalMs: number): number {
  const [tick, setTick] = useState(0)
  useInterval(() => setTick((t) => t + 1), pages > 1 ? intervalMs : null)
  return pageAt(tick, pages)
}
