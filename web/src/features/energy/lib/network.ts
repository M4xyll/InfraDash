import { isIP } from '@/lib/ip'

/**
 * Host and URL checks mirroring the server's normalisation, so the form can
 * tell when a destination really changes (which requires the stored secrets
 * again) and catch obvious typos before the round trip.
 */

/** As the server compares hosts: trimmed, lower case, no trailing dot. */
export function normalizeHost(host: string): string {
  return host.trim().replace(/\.$/, '').toLowerCase()
}

/** An IP address or a DNS name (letters, digits, dashes, dots). */
export function isHost(host: string): boolean {
  const h = normalizeHost(host)
  if (h === '' || h.length > 253) return false
  if (isIP(h)) return true
  return h
    .split('.')
    .every(
      (label) =>
        label.length > 0 &&
        label.length <= 63 &&
        /^[a-z0-9-]+$/.test(label) &&
        !label.startsWith('-') &&
        !label.endsWith('-'),
    )
}

/** BMC URL as the server stores it: trimmed, without trailing slashes. */
export function normalizeBmcUrl(url: string): string {
  return url.trim().replace(/\/+$/, '')
}

/**
 * i18n key of the problem with a Redfish URL, or null when it is
 * https://host[:port]. The password travels with every request (HTTP basic
 * authentication), so plain HTTP, paths and embedded credentials are refused.
 */
export function bmcUrlError(url: string): string | null {
  const value = normalizeBmcUrl(url)
  if (value === '') return 'common:validation.required'
  let parsed: URL
  try {
    parsed = new URL(value)
  } catch {
    return 'energy:validation.httpsUrl'
  }
  if (parsed.protocol !== 'https:' || parsed.hostname === '') return 'energy:validation.httpsUrl'
  if (
    parsed.username !== '' ||
    parsed.password !== '' ||
    (parsed.pathname !== '' && parsed.pathname !== '/') ||
    parsed.search !== '' ||
    parsed.hash !== ''
  ) {
    return 'energy:validation.urlExtra'
  }
  return null
}

/** SHA-256 fingerprint: 64 hex digits, colons optional (as the server parses it). */
export function isSha256Fingerprint(value: string): boolean {
  return /^[0-9a-f]{64}$/i.test(value.trim().replace(/:/g, ''))
}
