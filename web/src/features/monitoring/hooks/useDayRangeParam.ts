import { useCallback, useMemo } from 'react'
import { useSearchParams } from 'react-router'

import { parseDayRange, type DayRange } from '../lib/dateRange'

/**
 * Day range kept in the URL (`from`, `to`). Both bounds change in a single
 * navigation: two consecutive setSearchParams calls would drop the first.
 */
export function useDayRangeParam(): [DayRange, (range: DayRange) => void] {
  const [searchParams, setSearchParams] = useSearchParams()
  const from = searchParams.get('from')
  const to = searchParams.get('to')
  const range = useMemo(() => parseDayRange(from, to), [from, to])
  const setRange = useCallback(
    (next: DayRange) =>
      setSearchParams((prev) => {
        const p = new URLSearchParams(prev)
        for (const [key, value] of [
          ['from', next.from],
          ['to', next.to],
        ] as const) {
          if (value) p.set(key, value)
          else p.delete(key)
        }
        p.delete('offset')
        return p
      }),
    [setSearchParams],
  )
  return [range, setRange]
}
