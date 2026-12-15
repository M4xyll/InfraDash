import { createContext, useCallback, useContext, useSyncExternalStore } from 'react'

import type { TopologyState, TopologyStore } from './topologyStore'

/** Provides the page's TopologyStore to the canvas, nodes and panels. */
export const TopologyStoreContext = createContext<TopologyStore | null>(null)

/** The page's TopologyStore (actions). */
export function useTopologyStoreApi(): TopologyStore {
  const store = useContext(TopologyStoreContext)
  if (!store) throw new Error('useTopologyStoreApi must be used inside TopologyStoreContext')
  return store
}

/**
 * Subscribes to a slice of the topology state. The selector must return a
 * stable value (a field of the state, a primitive) to avoid extra renders.
 */
export function useTopologyStore<T>(selector: (state: TopologyState) => T): T {
  const store = useTopologyStoreApi()
  const get = useCallback(() => selector(store.getState()), [store, selector])
  return useSyncExternalStore(store.subscribe, get, get)
}
