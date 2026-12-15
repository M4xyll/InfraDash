import { useCallback, useSyncExternalStore } from 'react'

/** Live result of a CSS media query (e.g. '(min-width: 1024px)'). */
export function useMediaQuery(query: string): boolean {
  const subscribe = useCallback(
    (onChange: () => void) => {
      const mql = window.matchMedia(query)
      mql.addEventListener('change', onChange)
      return () => mql.removeEventListener('change', onChange)
    },
    [query],
  )
  const get = useCallback(() => window.matchMedia(query).matches, [query])
  return useSyncExternalStore(subscribe, get, () => false)
}

/** Tailwind `lg` breakpoint and up. */
export function useIsDesktop(): boolean {
  return useMediaQuery('(min-width: 64rem)')
}
