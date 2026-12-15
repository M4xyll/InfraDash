import { useSyncExternalStore } from 'react'

type Listener = () => void

/** One shared interval per resolution, started on first subscriber. */
class Clock {
  private now = Date.now()
  private readonly listeners = new Set<Listener>()
  private timer: number | null = null
  private readonly resolutionMs: number

  constructor(resolutionMs: number) {
    this.resolutionMs = resolutionMs
  }

  subscribe = (listener: Listener): (() => void) => {
    this.listeners.add(listener)
    if (this.timer === null) {
      this.timer = window.setInterval(this.tick, this.resolutionMs)
    }
    return () => {
      this.listeners.delete(listener)
      if (this.listeners.size === 0 && this.timer !== null) {
        window.clearInterval(this.timer)
        this.timer = null
      }
    }
  }

  getSnapshot = (): number => {
    // An idle clock does not tick, so the first render after a quiet period
    // would otherwise use a time from minutes ago (a recent event would read
    // "in 5 minutes"). Refreshing at most once per resolution keeps the
    // snapshot stable between reads, as useSyncExternalStore requires.
    if (this.timer === null && Math.abs(Date.now() - this.now) >= this.resolutionMs) {
      this.now = Date.now()
    }
    return this.now
  }

  private tick = () => {
    this.now = Date.now()
    this.listeners.forEach((l) => l())
  }
}

/**
 * Shared clocks: every component asking for "now" at the same resolution
 * re-renders from one interval instead of one timer per component.
 */
const clocks = new Map<number, Clock>()

function clock(resolutionMs: number): Clock {
  let c = clocks.get(resolutionMs)
  if (!c) {
    c = new Clock(resolutionMs)
    clocks.set(resolutionMs, c)
  }
  return c
}

/** Current time (ms), refreshed every `resolutionMs` (default 15 s). */
export function useNow(resolutionMs = 15_000): number {
  const c = clock(resolutionMs)
  return useSyncExternalStore(c.subscribe, c.getSnapshot, c.getSnapshot)
}
