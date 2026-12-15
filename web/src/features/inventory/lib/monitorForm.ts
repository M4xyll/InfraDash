import type { Asset, CreateMonitorRequest, MonitorType } from '@/api/types'
import { zs } from '@/components/forms/schemas'
import { z } from '@/lib/zod'

/** Check intervals offered by the quick form (seconds). */
export const QUICK_INTERVALS = [30, 60, 300] as const

/**
 * Quick "add monitor" form of the asset page. Mirrors docs/api.md §7:
 * tcp requires a port, http needs an http(s) URL, icmp/tcp a host or IP.
 */
export const quickMonitorSchema = z
  .object({
    name: zs.requiredString(128),
    type: z.enum(['icmp', 'tcp', 'http']),
    target: zs.requiredString(2048),
    port: zs.nullableNumber({ min: 1, max: 65_535, int: true }),
    interval_seconds: z.number().int().min(10).max(86_400),
  })
  .superRefine((v, ctx) => {
    if (v.type === 'tcp' && v.port === null) {
      ctx.addIssue({ code: 'custom', path: ['port'], message: 'common:validation.required' })
    }
    if (v.type === 'http' && !/^https?:\/\/\S+$/i.test(v.target)) {
      ctx.addIssue({ code: 'custom', path: ['target'], message: 'common:validation.url' })
    }
    if (v.type !== 'http' && /[\s/]/.test(v.target)) {
      ctx.addIssue({
        code: 'custom',
        path: ['target'],
        message: 'inventory:validation.monitorHost',
      })
    }
  })

export type QuickMonitorInput = z.input<typeof quickMonitorSchema>
export type QuickMonitorValues = z.output<typeof quickMonitorSchema>

/** Best default target: the primary IP, else the hostname, else nothing. */
export function defaultTarget(asset: Pick<Asset, 'primary_ip' | 'hostname'>): string {
  return asset.primary_ip ?? asset.hostname.trim()
}

/** Target suggestion when the type changes (an URL for http, the host otherwise). */
export function targetForType(
  type: MonitorType,
  asset: Pick<Asset, 'primary_ip' | 'hostname'>,
): string {
  const host = defaultTarget(asset)
  if (type !== 'http') return host
  if (!host) return ''
  // Bracket IPv6 literals in URLs (RFC 3986).
  return `http://${host.includes(':') ? `[${host}]` : host}`
}

/** Sensible defaults: ICMP on the primary IP every minute. */
export function defaultQuickMonitor(
  asset: Pick<Asset, 'name' | 'primary_ip' | 'hostname'>,
  name: string,
): QuickMonitorInput {
  return {
    name,
    type: 'icmp',
    target: defaultTarget(asset),
    port: null,
    interval_seconds: 60,
  }
}

/** POST /monitors body bound to the asset. */
export function toMonitorRequest(assetId: string, v: QuickMonitorValues): CreateMonitorRequest {
  return {
    asset_id: assetId,
    name: v.name,
    type: v.type,
    target: v.target,
    port: v.type === 'tcp' ? v.port : null,
    interval_seconds: v.interval_seconds,
    enabled: true,
  }
}
