import { readString, STORAGE_KEYS, writeString } from '@/lib/storage'

/**
 * Theme preference store. Must stay in sync with public/theme-init.js, which
 * applies the same logic before React loads (storage key "infradash.theme",
 * `data-theme` attribute on <html>).
 */

export type ThemePreference = 'light' | 'dark' | 'system'
export type ResolvedTheme = 'light' | 'dark'

export interface ThemeState {
  preference: ThemePreference
  resolved: ResolvedTheme
}

type Listener = () => void

const listeners = new Set<Listener>()
const LIGHT_QUERY = '(prefers-color-scheme: light)'

function readPreference(): ThemePreference {
  const stored = readString(STORAGE_KEYS.theme)
  return stored === 'light' || stored === 'dark' || stored === 'system' ? stored : 'system'
}

function systemTheme(): ResolvedTheme {
  if (typeof window === 'undefined' || !window.matchMedia) return 'dark'
  return window.matchMedia(LIGHT_QUERY).matches ? 'light' : 'dark'
}

function resolve(preference: ThemePreference): ResolvedTheme {
  return preference === 'system' ? systemTheme() : preference
}

let state: ThemeState = { preference: readPreference(), resolved: resolve(readPreference()) }

function apply(): void {
  const root = document.documentElement
  root.setAttribute('data-theme', state.resolved)
  root.style.colorScheme = state.resolved
  const meta = document.querySelector('meta[name="theme-color"]')
  meta?.setAttribute('content', state.resolved === 'dark' ? '#070b11' : '#eef1f5')
}

function update(preference: ThemePreference): void {
  const next: ThemeState = { preference, resolved: resolve(preference) }
  if (next.preference === state.preference && next.resolved === state.resolved) return
  state = next
  apply()
  listeners.forEach((l) => l())
}

/** Current theme state (stable object until it changes). */
export function getThemeState(): ThemeState {
  return state
}

/** Persists and applies a theme preference. */
export function setThemePreference(preference: ThemePreference): void {
  writeString(STORAGE_KEYS.theme, preference)
  // Briefly disable transitions so the whole UI switches in one frame.
  const root = document.documentElement
  root.setAttribute('data-theme-switching', '')
  update(preference)
  window.setTimeout(() => root.removeAttribute('data-theme-switching'), 0)
}

/** Subscribes to theme changes (preference or OS theme when "system"). */
export function subscribeTheme(listener: Listener): () => void {
  listeners.add(listener)
  return () => listeners.delete(listener)
}

let started = false

/** Starts following OS theme changes; idempotent. Called once at boot. */
export function initTheme(): void {
  if (started || typeof window === 'undefined') return
  started = true
  apply()
  window.matchMedia?.(LIGHT_QUERY).addEventListener('change', () => {
    if (state.preference === 'system') update('system')
  })
  // Keep tabs in sync.
  window.addEventListener('storage', (event) => {
    if (event.key === `infradash.${STORAGE_KEYS.theme}`) update(readPreference())
  })
}
