import type { Asset, LiveMetrics } from '@/api/types'
import { formatBytes, getFormatLocale, type FormatLocale } from '@/lib/format'

/** Agent state shown in lists: none = no agent attached. */
export type AgentState = 'online' | 'offline' | 'revoked' | 'none'

/** Agent state of an asset. */
export function agentState(asset: Pick<Asset, 'agent'>): AgentState {
  const agent = asset.agent
  if (!agent) return 'none'
  if (agent.status === 'revoked') return 'revoked'
  return agent.online ? 'online' : 'offline'
}

/** Compact hardware specs (null parts are unknown). */
export interface SpecParts {
  cores: number | null
  memory: string | null
  disk: string | null
}

/** Specs of an asset, formatted for a table cell ("32 GiB", "1.8 TiB"). */
export function specParts(
  asset: Pick<Asset, 'cpu_cores' | 'memory_bytes' | 'disk_bytes'>,
): SpecParts {
  const bytes = (v: number | null) =>
    v === null || v <= 0 ? null : formatBytes(v, { decimals: 1 })
  return {
    cores: asset.cpu_cores === null || asset.cpu_cores <= 0 ? null : asset.cpu_cores,
    memory: bytes(asset.memory_bytes),
    disk: bytes(asset.disk_bytes),
  }
}

/** Newest of two live samples (the realtime store vs. the one embedded in the asset). */
export function pickLive(
  a: LiveMetrics | null | undefined,
  b: LiveMetrics | null | undefined,
): LiveMetrics | null {
  if (!a) return b ?? null
  if (!b) return a
  return Date.parse(a.ts) >= Date.parse(b.ts) ? a : b
}

/** Ratio of two values as a 0..100 percentage, or null when unknown. */
export function ratioPct(used: number | null | undefined, total: number | null | undefined) {
  if (used === null || used === undefined || total === null || total === undefined) return null
  if (!Number.isFinite(used) || !Number.isFinite(total) || total <= 0) return null
  return Math.max(0, Math.min(100, (used / total) * 100))
}

/** Memory usage of a live sample, in percent. */
export function memoryPct(live: LiveMetrics | null | undefined): number | null {
  return live ? ratioPct(live.mem_used, live.mem_total) : null
}

/** Disk usage of a live sample, in percent. */
export function diskPct(live: LiveMetrics | null | undefined): number | null {
  return live ? ratioPct(live.disk_used, live.disk_total) : null
}

/** Flag emoji of an ISO 3166-1 alpha-2 code ("FR" → 🇫🇷), '' when invalid. */
export function countryFlag(code: string | null | undefined): string {
  const cc = (code ?? '').trim().toUpperCase()
  if (!/^[A-Z]{2}$/.test(cc)) return ''
  const base = 0x1f1e6 - 'A'.charCodeAt(0)
  return String.fromCodePoint(base + cc.charCodeAt(0), base + cc.charCodeAt(1))
}

const regionNames = new Map<FormatLocale, Intl.DisplayNames | null>()

/** Localised country name of an ISO code ("FR" → "France"), or the code itself. */
export function countryName(code: string, locale: FormatLocale = getFormatLocale()): string {
  const cc = code.trim().toUpperCase()
  if (!/^[A-Z]{2}$/.test(cc)) return code
  if (!regionNames.has(locale)) {
    try {
      regionNames.set(locale, new Intl.DisplayNames([locale], { type: 'region' }))
    } catch {
      regionNames.set(locale, null)
    }
  }
  try {
    return regionNames.get(locale)?.of(cc) ?? cc
  } catch {
    return cc
  }
}

/**
 * Monthly cost from cents in the asset's currency ("€49.99", "49,99 €").
 * Unknown currency codes fall back to "49.99 XYZ".
 */
export function formatCost(
  cents: number | null | undefined,
  currency: string,
  locale: FormatLocale = getFormatLocale(),
): string | null {
  if (cents === null || cents === undefined || !Number.isFinite(cents)) return null
  const amount = cents / 100
  const code = currency.trim().toUpperCase()
  if (/^[A-Z]{3}$/.test(code)) {
    try {
      return new Intl.NumberFormat(locale === 'fr' ? 'fr-FR' : 'en-US', {
        style: 'currency',
        currency: code,
      }).format(amount)
    } catch {
      // Unknown ISO code: fall through to the plain rendering.
    }
  }
  const number = new Intl.NumberFormat(locale === 'fr' ? 'fr-FR' : 'en-US', {
    minimumFractionDigits: 2,
    maximumFractionDigits: 2,
  }).format(amount)
  // U+00A0 keeps the amount and its code on one line.
  return code ? `${number}\u00a0${code}` : number
}

/** Hostname worth showing under the name (hidden when it repeats the name). */
export function secondaryHostname(asset: Pick<Asset, 'name' | 'hostname'>): string | null {
  const host = asset.hostname.trim()
  if (!host || host.toLowerCase() === asset.name.trim().toLowerCase()) return null
  return host
}

/** Seconds elapsed since a timestamp, or null. */
export function secondsSince(ts: string | null | undefined, now: number): number | null {
  if (!ts) return null
  const at = Date.parse(ts)
  if (!Number.isFinite(at)) return null
  return Math.max(0, Math.floor((now - at) / 1000))
}

/** http(s) management link, or null: a stored `javascript:` URL must never become clickable. */
export function safeManagementUrl(url: string): string | null {
  const trimmed = url.trim()
  return /^https?:\/\/\S+$/i.test(trimmed) ? trimmed : null
}
