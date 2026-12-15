import type { LucideIcon } from 'lucide-react'
import { useEffect, useSyncExternalStore } from 'react'

/** A contextual command shown in the command palette. */
export interface PaletteCommand {
  id: string
  label: string
  icon?: LucideIcon
  /** Extra words matched by the palette search. */
  keywords?: string[]
  shortcut?: string
  onSelect: () => void
}

type Listener = () => void
const listeners = new Set<Listener>()
const registry = new Map<string, readonly PaletteCommand[]>()
let snapshot: readonly PaletteCommand[] = []

function emit() {
  snapshot = [...registry.values()].flat()
  listeners.forEach((l) => l())
}

let seq = 0

/**
 * Registers page-specific commands ("Add subnet", "Run check now") while the
 * component is mounted. Pass a memoised array (useMemo) to avoid churn.
 */
export function useRegisterCommands(commands: readonly PaletteCommand[]): void {
  useEffect(() => {
    const key = `cmd-${++seq}`
    registry.set(key, commands)
    emit()
    return () => {
      registry.delete(key)
      emit()
    }
  }, [commands])
}

/** Commands currently registered by mounted pages. */
export function useContextCommands(): readonly PaletteCommand[] {
  return useSyncExternalStore(
    (l) => {
      listeners.add(l)
      return () => {
        listeners.delete(l)
      }
    },
    () => snapshot,
    () => snapshot,
  )
}
