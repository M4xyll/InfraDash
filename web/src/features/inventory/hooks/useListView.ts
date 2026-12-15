import { useCallback } from 'react'
import { useSearchParams } from 'react-router'

import type { AssetKind } from '@/api/types'
import { readString, writeString } from '@/lib/storage'

import { parseView, viewStorageKey, type ListView } from '../lib/viewMode'

/**
 * Current presentation of a list (`?view=`), falling back to the last one
 * used for this kind so the choice sticks across visits.
 */
export function useListView(kind: AssetKind): [ListView, (view: ListView) => void] {
  const [params, setParams] = useSearchParams()
  const view = parseView(params.get('view') ?? readString(viewStorageKey(kind)), kind)
  const setView = useCallback(
    (next: ListView) => {
      writeString(viewStorageKey(kind), next)
      setParams(
        (prev) => {
          const p = new URLSearchParams(prev)
          if (next === 'table') p.delete('view')
          else p.set('view', next)
          return p
        },
        { replace: true },
      )
    },
    [kind, setParams],
  )
  return [view, setView]
}
