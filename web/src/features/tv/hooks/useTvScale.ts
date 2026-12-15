import { useEffect } from 'react'

/**
 * Root font size of the TV view: proportional to the viewport (the layout is
 * designed on a 16:9 canvas of 133 × 75 rem), so a 4K wall screen and a
 * laptop show the same composition. Every rem-based utility scales with it.
 */
export const TV_ROOT_FONT_SIZE = 'clamp(12px, min(0.75vw, 1.333vh), 96px)'

/** Applies the TV scale to <html> while mounted. */
export function useTvScale(): void {
  useEffect(() => {
    const root = document.documentElement
    const previous = root.style.fontSize
    root.style.fontSize = TV_ROOT_FONT_SIZE
    return () => {
      root.style.fontSize = previous
    }
  }, [])
}
