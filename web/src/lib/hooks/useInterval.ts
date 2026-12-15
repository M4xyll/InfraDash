import { useEffect, useEffectEvent } from 'react'

/**
 * Calls `callback` every `delayMs`. Pass `null` to pause. The callback may
 * change between renders without restarting the timer.
 */
export function useInterval(callback: () => void, delayMs: number | null): void {
  const tick = useEffectEvent(callback)
  useEffect(() => {
    if (delayMs === null) return
    const id = window.setInterval(() => tick(), delayMs)
    return () => window.clearInterval(id)
  }, [delayMs])
}
