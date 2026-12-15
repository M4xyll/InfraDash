import { useSyncExternalStore } from 'react'

type Listener = () => void
const listeners = new Set<Listener>()
let open = false

/** Opens/closes the command palette from anywhere (e.g. a search button). */
export function setCommandPaletteOpen(next: boolean): void {
  open = next
  listeners.forEach((l) => l())
}

/** Open state of the command palette. */
export function useCommandPaletteOpen(): boolean {
  return useSyncExternalStore(
    (l) => {
      listeners.add(l)
      return () => {
        listeners.delete(l)
      }
    },
    () => open,
    () => open,
  )
}
