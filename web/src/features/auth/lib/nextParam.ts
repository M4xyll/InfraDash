/** Routes that must never be used as a post-login destination. */
const AUTH_PATHS = ['/login', '/setup']

/**
 * Sanitises a `?next=` value: only same-origin absolute paths are accepted
 * (no scheme, no protocol-relative "//host", no backslashes, no control
 * characters), and auth pages are rejected to avoid loops. Returns null when
 * the value cannot be used.
 */
export function safeNext(raw: string | null | undefined): string | null {
  if (!raw || raw.length > 2048) return null
  if (!raw.startsWith('/') || raw.startsWith('//')) return null
  // eslint-disable-next-line no-control-regex
  if (/[\\\u0000-\u001f\u007f]/.test(raw)) return null
  const path = raw.split(/[?#]/, 1)[0] ?? ''
  if (AUTH_PATHS.some((p) => path === p || path.startsWith(`${p}/`))) return null
  return raw
}

/** `/login` URL that comes back to `next` after signing in ("/" is omitted). */
export function loginPath(next?: string | null, base = '/login'): string {
  const target = safeNext(next)
  return target && target !== '/' ? `${base}?next=${encodeURIComponent(target)}` : base
}
