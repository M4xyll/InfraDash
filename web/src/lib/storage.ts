/**
 * Safe Web Storage helpers. Keys are namespaced with "infradash." and every
 * access is guarded: storage can throw (privacy mode, quota) and must never
 * break rendering.
 */

const PREFIX = 'infradash.'

type Area = 'local' | 'session'

function area(kind: Area): Storage | null {
  try {
    return kind === 'local' ? window.localStorage : window.sessionStorage
  } catch {
    return null
  }
}

/** Reads a raw string. */
export function readString(key: string, kind: Area = 'local'): string | null {
  try {
    return area(kind)?.getItem(PREFIX + key) ?? null
  } catch {
    return null
  }
}

/** Writes a raw string (null removes the key). */
export function writeString(key: string, value: string | null, kind: Area = 'local'): void {
  try {
    const store = area(kind)
    if (!store) return
    if (value === null) store.removeItem(PREFIX + key)
    else store.setItem(PREFIX + key, value)
  } catch {
    // ignore quota / privacy-mode failures
  }
}

/** Reads a JSON value, returning `fallback` when missing or invalid. */
export function readJSON<T>(key: string, fallback: T, kind: Area = 'local'): T {
  const raw = readString(key, kind)
  if (raw === null) return fallback
  try {
    return JSON.parse(raw) as T
  } catch {
    return fallback
  }
}

/** Writes a JSON value (undefined removes the key). */
export function writeJSON(key: string, value: unknown, kind: Area = 'local'): void {
  writeString(key, value === undefined ? null : JSON.stringify(value), kind)
}

/** Removes a key. */
export function removeKey(key: string, kind: Area = 'local'): void {
  writeString(key, null, kind)
}

/** Storage keys used by the foundation (keep in one place). */
export const STORAGE_KEYS = {
  theme: 'theme',
  language: 'lang',
  sidebarCollapsed: 'sidebar.collapsed',
  kioskToken: 'kiosk.token',
  timeRange: 'time-range',
} as const
