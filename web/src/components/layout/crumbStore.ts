import { useEffect, useSyncExternalStore } from 'react'

import type { DynamicCrumbs } from './crumbTrail'

type Listener = () => void
const listeners = new Set<Listener>()
let current: DynamicCrumbs | null = null

function set(value: DynamicCrumbs | null) {
  current = value
  listeners.forEach((l) => l())
}

/**
 * Publishes crumbs while mounted. They travel serialized so that callers
 * rebuilding an equal trail on every render do not re-publish it each time.
 */
function usePublish(serialized: string | null): void {
  useEffect(() => {
    if (serialized === null) return
    set(JSON.parse(serialized) as DynamicCrumbs)
    return () => set(null)
  }, [serialized])
}

/**
 * Appends a final breadcrumb to the top bar while mounted, e.g. with the
 * name of the asset being viewed: `useTopbarCrumb(asset?.name)`.
 */
export function useTopbarCrumb(label: string | null | undefined): void {
  const value: DynamicCrumbs | null = label
    ? { crumbs: [{ label }], replaceRouteCrumb: false }
    : null
  usePublish(value ? JSON.stringify(value) : null)
}

/**
 * Replaces the route's own crumb with `trail` while mounted, so the top bar
 * shows the same path as the page breadcrumb (last item = current page).
 */
export function useTopbarTrail(
  trail: readonly { label: string; to?: string }[] | null | undefined,
): void {
  const value: DynamicCrumbs | null =
    trail && trail.length > 0 ? { crumbs: trail, replaceRouteCrumb: true } : null
  usePublish(value ? JSON.stringify(value) : null)
}

/** Current dynamic crumbs (read by the top bar). */
export function useDynamicCrumbs(): DynamicCrumbs | null {
  return useSyncExternalStore(
    (l) => {
      listeners.add(l)
      return () => {
        listeners.delete(l)
      }
    },
    () => current,
    () => current,
  )
}
