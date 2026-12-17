import { z } from '@/lib/zod'

import type { Settings, SettingsPatch } from '@/api/types'

/**
 * Server bounds of every numeric setting (internal/server/settings/store.go,
 * docs/api.md §2). The form mirrors them so mistakes show before saving.
 */
export const SETTINGS_RANGES = {
  'bandwidth.total_capacity_mbps': { min: 0, max: 100_000_000 },
  'realtime.update_ms': { min: 500, max: 10_000 },
  'metrics.raw_retention_hours': { min: 6, max: 720 },
  'metrics.rollup_retention_days': { min: 7, max: 1095 },
  'monitoring.results_retention_days': { min: 1, max: 365 },
  'audit.retention_days': { min: 30, max: 3650 },
  'security.session_idle_minutes': { min: 5, max: 10080 },
  'security.session_max_hours': { min: 1, max: 2160 },
  'alerts.storage_warn_pct': { min: 50, max: 100 },
  'alerts.bandwidth_warn_pct': { min: 10, max: 100 },
  'energy.hourly_retention_days': { min: 30, max: 3650 },
} as const satisfies Partial<Record<keyof Settings, { min: number; max: number }>>

export type RangedSetting = keyof typeof SETTINGS_RANGES

/** String limits of the server. */
export const SETTINGS_LIMITS = { instanceName: 64, publicUrl: 512 } as const

/** Whole number within a setting's range; empty field = "required". */
function ranged(key: RangedSetting) {
  const { min, max } = SETTINGS_RANGES[key]
  return z
    .number({
      error: (issue) =>
        issue.input === null || issue.input === undefined
          ? 'common:validation.required'
          : 'common:validation.number',
    })
    .int('common:validation.integer')
    .min(min, 'settings:validation.outOfRange')
    .max(max, 'settings:validation.outOfRange')
}

/** Same rule as the server's optionalHTTPURL: empty, or an absolute http(s) URL without credentials. */
function isPublicUrl(value: string): boolean {
  if (value === '') return true
  try {
    const url = new URL(value)
    return (
      (url.protocol === 'http:' || url.protocol === 'https:') &&
      url.host !== '' &&
      url.username === '' &&
      url.password === ''
    )
  } catch {
    return false
  }
}

/**
 * Settings form. Values are nested by the dots of the wire keys so a 422
 * `details["instance.name"]` lands on the matching field.
 */
export const settingsSchema = z.object({
  instance: z.object({
    name: z
      .string()
      .trim()
      .min(1, 'common:validation.required')
      .max(SETTINGS_LIMITS.instanceName, 'common:validation.tooLong'),
    public_url: z
      .string()
      .trim()
      .max(SETTINGS_LIMITS.publicUrl, 'common:validation.tooLong')
      .refine(isPublicUrl, 'settings:validation.publicUrl'),
  }),
  bandwidth: z.object({ total_capacity_mbps: ranged('bandwidth.total_capacity_mbps') }),
  realtime: z.object({ update_ms: ranged('realtime.update_ms') }),
  metrics: z.object({
    raw_retention_hours: ranged('metrics.raw_retention_hours'),
    rollup_retention_days: ranged('metrics.rollup_retention_days'),
  }),
  monitoring: z.object({ results_retention_days: ranged('monitoring.results_retention_days') }),
  audit: z.object({ retention_days: ranged('audit.retention_days') }),
  security: z.object({
    session_idle_minutes: ranged('security.session_idle_minutes'),
    session_max_hours: ranged('security.session_max_hours'),
    require_2fa: z.boolean(),
  }),
  alerts: z.object({
    storage_warn_pct: ranged('alerts.storage_warn_pct'),
    bandwidth_warn_pct: ranged('alerts.bandwidth_warn_pct'),
  }),
  energy: z.object({ hourly_retention_days: ranged('energy.hourly_retention_days') }),
  features: z.object({ backups: z.boolean(), ddos: z.boolean(), energy: z.boolean() }),
})
export type SettingsFormInput = z.input<typeof settingsSchema>
export type SettingsFormValues = z.output<typeof settingsSchema>

/** Wire settings → form values. */
export function toFormValues(s: Settings): SettingsFormInput {
  return {
    instance: { name: s['instance.name'], public_url: s['instance.public_url'] },
    bandwidth: { total_capacity_mbps: s['bandwidth.total_capacity_mbps'] },
    realtime: { update_ms: s['realtime.update_ms'] },
    metrics: {
      raw_retention_hours: s['metrics.raw_retention_hours'],
      rollup_retention_days: s['metrics.rollup_retention_days'],
    },
    monitoring: { results_retention_days: s['monitoring.results_retention_days'] },
    audit: { retention_days: s['audit.retention_days'] },
    security: {
      session_idle_minutes: s['security.session_idle_minutes'],
      session_max_hours: s['security.session_max_hours'],
      require_2fa: s['security.require_2fa'],
    },
    alerts: {
      storage_warn_pct: s['alerts.storage_warn_pct'],
      bandwidth_warn_pct: s['alerts.bandwidth_warn_pct'],
    },
    energy: { hourly_retention_days: s['energy.hourly_retention_days'] },
    features: {
      backups: s['features.backups'],
      ddos: s['features.ddos'],
      energy: s['features.energy'],
    },
  }
}

/** Form values → wire settings. */
export function fromFormValues(v: SettingsFormValues): Settings {
  return {
    'instance.name': v.instance.name,
    'instance.public_url': v.instance.public_url,
    'bandwidth.total_capacity_mbps': v.bandwidth.total_capacity_mbps,
    'realtime.update_ms': v.realtime.update_ms,
    'metrics.raw_retention_hours': v.metrics.raw_retention_hours,
    'metrics.rollup_retention_days': v.metrics.rollup_retention_days,
    'monitoring.results_retention_days': v.monitoring.results_retention_days,
    'audit.retention_days': v.audit.retention_days,
    'security.session_idle_minutes': v.security.session_idle_minutes,
    'security.session_max_hours': v.security.session_max_hours,
    'security.require_2fa': v.security.require_2fa,
    'alerts.storage_warn_pct': v.alerts.storage_warn_pct,
    'alerts.bandwidth_warn_pct': v.alerts.bandwidth_warn_pct,
    'energy.hourly_retention_days': v.energy.hourly_retention_days,
    'features.backups': v.features.backups,
    'features.ddos': v.features.ddos,
    'features.energy': v.features.energy,
  }
}

/** Only the settings that differ from `current` (PATCH is partial; unchanged keys are not audited). */
export function settingsPatch(current: Settings, next: Settings): SettingsPatch {
  const patch: SettingsPatch = {}
  for (const key of Object.keys(next) as (keyof Settings)[]) {
    if (next[key] !== current[key]) Object.assign(patch, { [key]: next[key] })
  }
  return patch
}

/** Server defaults, shown next to each field ("Default: 48"). */
export const SETTINGS_DEFAULTS: Settings = {
  'instance.name': 'InfraDash',
  'instance.public_url': '',
  'bandwidth.total_capacity_mbps': 0,
  'realtime.update_ms': 5_000,
  'metrics.raw_retention_hours': 48,
  'metrics.rollup_retention_days': 90,
  'monitoring.results_retention_days': 30,
  'audit.retention_days': 365,
  'security.session_idle_minutes': 720,
  'security.session_max_hours': 168,
  'security.require_2fa': false,
  'alerts.storage_warn_pct': 85,
  'alerts.bandwidth_warn_pct': 80,
  'energy.hourly_retention_days': 730,
  'features.backups': true,
  'features.ddos': true,
  'features.energy': false,
}
