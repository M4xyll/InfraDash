import { useCallback, useEffect, useMemo, useState } from 'react'

import { useDebounce } from '@/lib/hooks/useDebounce'

import { searchNodes } from '../lib/search'
import { selectModel } from '../state/selectors'
import { useTopologyStore } from '../state/storeContext'
import type { TopologyStore } from '../state/topologyStore'

export interface NodeSearch {
  query: string
  setQuery: (query: string) => void
  /** Matching node ids, best first. */
  matches: readonly string[]
  /** Index of the match the camera is on (-1 before the first jump). */
  index: number
  /** Moves to the next (+1) or previous (-1) match and returns its id. */
  step: (delta: 1 | -1) => string | null
}

/**
 * Search over the graph's nodes. Matches are highlighted on the canvas
 * (everything else dims) through the store, debounced so typing stays
 * smooth on large graphs.
 */
export function useNodeSearch(store: TopologyStore): NodeSearch {
  const model = useTopologyStore(selectModel)
  const [query, setQueryState] = useState('')
  const [index, setIndex] = useState(-1)
  const debounced = useDebounce(query, 120)
  const matches = useMemo(
    () => (model && debounced.trim().length > 0 ? searchNodes(model.nodes, debounced) : []),
    [model, debounced],
  )

  useEffect(() => {
    store.setMatches(new Set(matches))
  }, [matches, store])

  const setQuery = useCallback((next: string) => {
    setQueryState(next)
    setIndex(-1)
  }, [])

  const step = useCallback(
    (delta: 1 | -1) => {
      if (matches.length === 0) return null
      const next =
        index < 0
          ? delta === 1
            ? 0
            : matches.length - 1
          : (index + delta + matches.length) % matches.length
      setIndex(next)
      return matches[next] ?? null
    },
    [index, matches],
  )

  return { query, setQuery, matches, index: Math.min(index, matches.length - 1), step }
}
