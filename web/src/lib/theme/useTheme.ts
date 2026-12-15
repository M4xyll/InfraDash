import { useSyncExternalStore } from 'react'

import { getThemeState, setThemePreference, subscribeTheme, type ThemeState } from './themeStore'

/** Current theme + setter. Re-renders on preference or OS theme change. */
export function useTheme(): ThemeState & { setPreference: typeof setThemePreference } {
  const state = useSyncExternalStore(subscribeTheme, getThemeState, getThemeState)
  return { ...state, setPreference: setThemePreference }
}
