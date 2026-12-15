import { useEffect } from 'react'

import { getThemeState } from '@/lib/theme/themeStore'

const DARK_THEME_COLOR = '#070b11'

function applyDark(root: HTMLElement) {
  if (root.getAttribute('data-theme') !== 'dark') root.setAttribute('data-theme', 'dark')
  root.style.colorScheme = 'dark'
}

/**
 * The TV view is dark only (a bright wall screen is tiring and burns in).
 * Forces the dark tokens while mounted, even if the OS theme flips, and
 * restores the user's theme afterwards.
 */
export function useForceDarkTheme(): void {
  useEffect(() => {
    const root = document.documentElement
    const meta = document.querySelector('meta[name="theme-color"]')
    const previousMeta = meta?.getAttribute('content') ?? null
    applyDark(root)
    meta?.setAttribute('content', DARK_THEME_COLOR)
    // The theme store re-applies the preference when the OS theme changes.
    const observer = new MutationObserver(() => applyDark(root))
    observer.observe(root, { attributes: true, attributeFilter: ['data-theme'] })
    return () => {
      observer.disconnect()
      const { resolved } = getThemeState()
      root.setAttribute('data-theme', resolved)
      root.style.colorScheme = resolved
      if (previousMeta !== null) meta?.setAttribute('content', previousMeta)
    }
  }, [])
}
