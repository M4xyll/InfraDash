import { useCallback, useState } from 'react'

import { readJSON, writeJSON } from '@/lib/storage'

import { parsePrefs, PREFS_STORAGE_KEY, type TopologyPrefs } from '../lib/viewPrefs'

/** Canvas preferences persisted per browser (include toggles, snap, autosave...). */
export function useTopologyPrefs(): [TopologyPrefs, (patch: Partial<TopologyPrefs>) => void] {
  const [prefs, setPrefs] = useState(() => parsePrefs(readJSON<unknown>(PREFS_STORAGE_KEY, null)))
  const update = useCallback((patch: Partial<TopologyPrefs>) => {
    setPrefs((current) => {
      const next = { ...current, ...patch }
      writeJSON(PREFS_STORAGE_KEY, next)
      return next
    })
  }, [])
  return [prefs, update]
}
