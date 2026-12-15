import { useSyncExternalStore } from 'react'

import { readString, STORAGE_KEYS, writeString } from '@/lib/storage'

type Listener = () => void
const listeners = new Set<Listener>()
let collapsed = readString(STORAGE_KEYS.sidebarCollapsed) === 'true'

function subscribe(l: Listener) {
  listeners.add(l)
  return () => {
    listeners.delete(l)
  }
}

/** Persisted collapsed state of the desktop sidebar. */
export function useSidebarCollapsed(): [boolean, (next: boolean) => void] {
  const value = useSyncExternalStore(
    subscribe,
    () => collapsed,
    () => collapsed,
  )
  return [
    value,
    (next: boolean) => {
      collapsed = next
      writeString(STORAGE_KEYS.sidebarCollapsed, String(next))
      listeners.forEach((l) => l())
    },
  ]
}
