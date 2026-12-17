import { describe, expect, it } from 'vitest'

import type { Settings } from '@/api/types'

import {
  fromFormValues,
  SETTINGS_RANGES,
  settingsPatch,
  settingsSchema,
  toFormValues,
  type RangedSetting,
} from './schema'

const defaults: Settings = {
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

/** Form values with one wire key replaced. */
function withValue(key: keyof Settings, value: unknown) {
  const values = toFormValues(defaults) as unknown as Record<string, Record<string, unknown>>
  const [group = '', field = ''] = key.split('.')
  const section = values[group] ?? {}
  section[field] = value
  return values
}

function errorPath(key: keyof Settings, value: unknown): string | null {
  const result = settingsSchema.safeParse(withValue(key, value))
  if (result.success) return null
  return result.error.issues[0]?.message ?? null
}

describe('settingsSchema', () => {
  it('accepts the server defaults', () => {
    expect(settingsSchema.safeParse(toFormValues(defaults)).success).toBe(true)
  })

  it.each(Object.entries(SETTINGS_RANGES) as [RangedSetting, { min: number; max: number }][])(
    'mirrors the server range of %s',
    (key, { min, max }) => {
      expect(errorPath(key, min)).toBeNull()
      expect(errorPath(key, max)).toBeNull()
      expect(errorPath(key, min - 1)).toBe('settings:validation.outOfRange')
      expect(errorPath(key, max + 1)).toBe('settings:validation.outOfRange')
    },
  )

  it('documents the ranges of docs/api.md', () => {
    expect(SETTINGS_RANGES['metrics.raw_retention_hours']).toEqual({ min: 6, max: 720 })
    expect(SETTINGS_RANGES['audit.retention_days']).toEqual({ min: 30, max: 3650 })
    expect(SETTINGS_RANGES['security.session_idle_minutes']).toEqual({ min: 5, max: 10080 })
    expect(SETTINGS_RANGES['alerts.bandwidth_warn_pct']).toEqual({ min: 10, max: 100 })
  })

  it('rejects empty, fractional and non-numeric values', () => {
    expect(errorPath('audit.retention_days', null)).toBe('common:validation.required')
    expect(errorPath('audit.retention_days', 40.5)).toBe('common:validation.integer')
    expect(errorPath('audit.retention_days', Number.NaN)).toBe('common:validation.number')
  })

  it('validates the instance name and public URL', () => {
    expect(errorPath('instance.name', '   ')).toBe('common:validation.required')
    expect(errorPath('instance.name', 'x'.repeat(65))).toBe('common:validation.tooLong')
    expect(errorPath('instance.public_url', 'https://dash.example.com')).toBeNull()
    expect(errorPath('instance.public_url', 'http://10.0.0.2:8080/')).toBeNull()
    expect(errorPath('instance.public_url', '')).toBeNull()
    expect(errorPath('instance.public_url', 'dash.example.com')).toBe(
      'settings:validation.publicUrl',
    )
    expect(errorPath('instance.public_url', 'ftp://dash.example.com')).toBe(
      'settings:validation.publicUrl',
    )
    expect(errorPath('instance.public_url', 'https://user:pw@dash.example.com')).toBe(
      'settings:validation.publicUrl',
    )
  })

  it('trims text fields', () => {
    const parsed = settingsSchema.parse(withValue('instance.name', '  Lab  '))
    expect(parsed.instance.name).toBe('Lab')
  })
})

describe('settings conversions', () => {
  it('round-trips wire settings', () => {
    const parsed = settingsSchema.parse(toFormValues(defaults))
    expect(fromFormValues(parsed)).toEqual(defaults)
  })

  it('patches only changed keys', () => {
    const next = { ...defaults, 'audit.retention_days': 400, 'security.require_2fa': true }
    expect(settingsPatch(defaults, next)).toEqual({
      'audit.retention_days': 400,
      'security.require_2fa': true,
    })
    expect(settingsPatch(defaults, defaults)).toEqual({})
  })
})
