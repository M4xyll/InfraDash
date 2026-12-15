/** Kind of device behind a session, for its icon. */
export type DeviceKind = 'desktop' | 'mobile' | 'tablet' | 'cli' | 'unknown'

/** What a session's User-Agent says, reduced to what people recognise. */
export interface DeviceInfo {
  /** "Firefox", "Chrome", "Safari", "curl"... null when unrecognised. */
  browser: string | null
  /** "Windows", "macOS", "iOS", "Android", "Linux"... null when unrecognised. */
  os: string | null
  kind: DeviceKind
}

/** Order matters: Edge and Opera also announce "Chrome", Chrome also announces "Safari". */
const BROWSERS: [RegExp, string][] = [
  [/\bEdg(?:e|A|iOS)?\//, 'Edge'],
  [/\b(?:OPR|Opera)\//, 'Opera'],
  [/\bSamsungBrowser\//, 'Samsung Internet'],
  [/\bVivaldi\//, 'Vivaldi'],
  [/\b(?:Firefox|FxiOS)\//, 'Firefox'],
  [/\b(?:Chrome|CriOS|Chromium)\//, 'Chrome'],
  [/\bVersion\/[\d.]+.*Safari\//, 'Safari'],
]

const CLIENTS: [RegExp, string][] = [
  [/^curl\//i, 'curl'],
  [/^Wget\//i, 'Wget'],
  [/^Go-http-client\//, 'Go client'],
  [/^python-requests\//i, 'Python'],
  [/^PostmanRuntime\//, 'Postman'],
  [/^HTTPie\//i, 'HTTPie'],
  [/^infradash/i, 'InfraDash CLI'],
]

const SYSTEMS: [RegExp, string][] = [
  [/\b(?:iPhone|iPod)\b/, 'iOS'],
  [/\biPad\b/, 'iPadOS'],
  [/\bAndroid\b/, 'Android'],
  [/\bCrOS\b/, 'ChromeOS'],
  [/\bWindows\b/, 'Windows'],
  [/\bMac OS X\b|\bMacintosh\b/, 'macOS'],
  [/\bLinux\b|\bX11\b/, 'Linux'],
]

/** Parses a User-Agent string; unknown parts are null. */
export function parseUserAgent(ua: string | null | undefined): DeviceInfo {
  const value = (ua ?? '').trim()
  if (!value) return { browser: null, os: null, kind: 'unknown' }
  const client = CLIENTS.find(([re]) => re.test(value))
  if (client) return { browser: client[1], os: null, kind: 'cli' }
  const browser = BROWSERS.find(([re]) => re.test(value))?.[1] ?? null
  const os = SYSTEMS.find(([re]) => re.test(value))?.[1] ?? null
  let kind: DeviceKind = 'unknown'
  if (
    os === 'iPadOS' ||
    /\bTablet\b/i.test(value) ||
    (os === 'Android' && !/\bMobile\b/.test(value))
  ) {
    kind = 'tablet'
  } else if (os === 'iOS' || /\bMobile\b/.test(value)) {
    kind = 'mobile'
  } else if (browser || os) {
    kind = 'desktop'
  }
  return { browser, os, kind }
}

/**
 * i18n key and values of a session's label: "Firefox on Linux", "Safari",
 * "Unknown device". The words "on"/"sur" belong to the translation.
 */
export function deviceLabel(info: DeviceInfo): { key: string; values: Record<string, string> } {
  if (info.browser && info.os) {
    return { key: 'sessions.device.browserOnOs', values: { browser: info.browser, os: info.os } }
  }
  if (info.browser) return { key: 'sessions.device.only', values: { name: info.browser } }
  if (info.os) return { key: 'sessions.device.only', values: { name: info.os } }
  return { key: 'sessions.device.unknown', values: {} }
}
