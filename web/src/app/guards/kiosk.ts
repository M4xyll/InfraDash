import { getAuthMode, setBearerToken } from '@/api/session'
import { readString, STORAGE_KEYS, writeString } from '@/lib/storage'

/** API/kiosk token format: "idt_" + 40 base62 characters. */
export const KIOSK_TOKEN_RE = /^idt_[A-Za-z0-9]{40}$/

/** Extracts a kiosk token from a URL fragment ("#token=idt_…"). */
export function parseKioskHash(hash: string): string | null {
  const raw = hash.startsWith('#') ? hash.slice(1) : hash
  if (!raw) return null
  const token = new URLSearchParams(raw).get('token')
  return token && KIOSK_TOKEN_RE.test(token) ? token : null
}

/** Kiosk token remembered for this browser tab. */
export function readKioskToken(): string | null {
  const token = readString(STORAGE_KEYS.kioskToken, 'session')
  return token && KIOSK_TOKEN_RE.test(token) ? token : null
}

/** Forgets the kiosk token and returns to session authentication. */
export function clearKioskToken(): void {
  writeString(STORAGE_KEYS.kioskToken, null, 'session')
  setBearerToken(null)
}

/**
 * Route loader of /tv: moves a "#token=…" fragment into sessionStorage (the
 * fragment never reaches the server or the access logs; TvGate then strips
 * it from the address bar) and switches the API client to bearer mode.
 */
export function kioskLoader(): null {
  const fromHash = parseKioskHash(window.location.hash)
  if (fromHash) writeString(STORAGE_KEYS.kioskToken, fromHash, 'session')
  const token = readKioskToken()
  const mode = getAuthMode()
  if (token && (mode.kind !== 'bearer' || mode.token !== token)) setBearerToken(token)
  return null
}

/** Leaves bearer mode when navigating out of the TV view. */
export function leaveKioskMode(pathname: string): void {
  if (getAuthMode().kind === 'bearer' && !pathname.startsWith('/tv')) setBearerToken(null)
}
