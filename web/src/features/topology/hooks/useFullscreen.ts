import { useCallback, useEffect, useSyncExternalStore } from 'react'

function subscribe(onChange: () => void): () => void {
  document.addEventListener('fullscreenchange', onChange)
  return () => document.removeEventListener('fullscreenchange', onChange)
}

const getActive = () => document.fullscreenElement === document.documentElement
const getServerActive = () => false

/** Fullscreen state of the topology page plus a toggle. */
export interface FullscreenState {
  supported: boolean
  active: boolean
  toggle: () => void
}

/**
 * Fullscreen for the topology workspace. The whole document goes
 * fullscreen, not the workspace element: menus, popovers, tooltips, dialogs
 * and toasts are portalled to <body> and would be invisible outside a
 * fullscreen element. While active, the page pins the workspace over the
 * app shell instead. Leaving the page exits fullscreen.
 */
export function useFullscreen(): FullscreenState {
  const active = useSyncExternalStore(subscribe, getActive, getServerActive)
  const supported = typeof document !== 'undefined' && document.fullscreenEnabled === true

  const toggle = useCallback(() => {
    if (document.fullscreenElement) void document.exitFullscreen().catch(() => undefined)
    else void document.documentElement.requestFullscreen().catch(() => undefined)
  }, [])

  useEffect(
    () => () => {
      if (getActive()) void document.exitFullscreen().catch(() => undefined)
    },
    [],
  )

  return { supported, active, toggle }
}
