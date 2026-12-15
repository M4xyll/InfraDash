import { useCallback, useSyncExternalStore } from 'react'

function subscribe(onChange: () => void) {
  document.addEventListener('fullscreenchange', onChange)
  return () => document.removeEventListener('fullscreenchange', onChange)
}

const isFullscreen = () => document.fullscreenElement !== null
const serverSnapshot = () => false

/** Fullscreen state of the page and a toggle (no-op where the API is unavailable). */
export function useFullscreen(): { active: boolean; supported: boolean; toggle: () => void } {
  const active = useSyncExternalStore(subscribe, isFullscreen, serverSnapshot)
  const supported = typeof document !== 'undefined' && document.fullscreenEnabled
  const toggle = useCallback(() => {
    // Rejections (no user gesture, kiosk policy) leave the page as it is.
    if (document.fullscreenElement) void document.exitFullscreen().catch(() => undefined)
    else void document.documentElement.requestFullscreen().catch(() => undefined)
  }, [])
  return { active, supported, toggle }
}
