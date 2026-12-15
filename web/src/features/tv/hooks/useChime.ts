import { useCallback, useEffect, useRef, useState } from 'react'

import { playChime } from '../lib/chime'

/** Sound state: off (not requested), blocked (browser waits for a gesture) or ready. */
export type ChimeState = 'off' | 'blocked' | 'ready'

/**
 * Lazily created AudioContext for the outage chime. Browsers only start audio
 * after a user gesture unless the kiosk allows autoplay, so the first
 * click or key press unlocks it.
 */
export function useChime(enabled: boolean): { state: ChimeState; ring: () => void } {
  const ctxRef = useRef<AudioContext | null>(null)
  const [running, setRunning] = useState(false)

  const ensure = useCallback((): AudioContext | null => {
    if (!enabled || typeof AudioContext === 'undefined') return null
    ctxRef.current ??= new AudioContext()
    const ctx = ctxRef.current
    if (ctx.state === 'suspended') {
      void ctx.resume().then(
        () => setRunning(ctx.state === 'running'),
        () => setRunning(false),
      )
    }
    return ctx
  }, [enabled])

  useEffect(() => {
    if (!enabled) return
    const unlock = () => {
      const ctx = ensure()
      if (ctx?.state === 'running') setRunning(true)
    }
    // Autoplay-enabled kiosks start immediately; others wait for a gesture.
    const id = window.setTimeout(unlock, 0)
    window.addEventListener('pointerdown', unlock)
    window.addEventListener('keydown', unlock)
    return () => {
      window.clearTimeout(id)
      window.removeEventListener('pointerdown', unlock)
      window.removeEventListener('keydown', unlock)
    }
  }, [enabled, ensure])

  useEffect(
    () => () => {
      void ctxRef.current?.close().catch(() => undefined)
      ctxRef.current = null
    },
    [],
  )

  const ring = useCallback(() => {
    const ctx = ensure()
    if (ctx?.state === 'running') playChime(ctx)
  }, [ensure])

  return { state: !enabled ? 'off' : running ? 'ready' : 'blocked', ring }
}
