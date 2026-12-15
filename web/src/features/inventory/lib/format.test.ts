import { describe, expect, it } from 'vitest'

import type { LiveMetrics } from '@/api/types'

import { makeAsset } from './fixtures.test-utils'
import {
  agentState,
  countryFlag,
  countryName,
  diskPct,
  formatCost,
  memoryPct,
  pickLive,
  ratioPct,
  safeManagementUrl,
  secondaryHostname,
  secondsSince,
  specParts,
} from './format'

const plain = (s: string | null) => s?.replace(/[\u00a0\u202f]/g, ' ') ?? null

function live(ts: string, extra: Partial<LiveMetrics> = {}): LiveMetrics {
  return {
    asset_id: 'a',
    ts,
    cpu_pct: 10,
    mem_used: 2,
    mem_total: 8,
    disk_used: null,
    disk_total: null,
    net_rx_bps: null,
    net_tx_bps: null,
    load1: null,
    ...extra,
  }
}

describe('agentState', () => {
  it('maps the agent brief', () => {
    expect(agentState({ agent: null })).toBe('none')
    const brief = {
      id: 'x',
      status: 'active' as const,
      online: true,
      version: '1',
      last_seen_at: null,
    }
    expect(agentState({ agent: brief })).toBe('online')
    expect(agentState({ agent: { ...brief, online: false } })).toBe('offline')
    expect(agentState({ agent: { ...brief, status: 'revoked' } })).toBe('revoked')
  })
})

describe('specParts', () => {
  it('formats known parts and hides unknown or zero ones', () => {
    const parts = specParts({ cpu_cores: 8, memory_bytes: 32 * 1024 ** 3, disk_bytes: null })
    expect(parts.cores).toBe(8)
    expect(plain(parts.memory)).toBe('32 GiB')
    expect(parts.disk).toBeNull()
    expect(specParts({ cpu_cores: 0, memory_bytes: 0, disk_bytes: 0 })).toEqual({
      cores: null,
      memory: null,
      disk: null,
    })
  })
})

describe('live samples', () => {
  it('pickLive keeps the newest sample', () => {
    const older = live('2026-01-01T00:00:00Z')
    const newer = live('2026-01-01T00:01:00Z')
    expect(pickLive(older, newer)).toBe(newer)
    expect(pickLive(newer, older)).toBe(newer)
    expect(pickLive(null, older)).toBe(older)
    expect(pickLive(undefined, null)).toBeNull()
  })

  it('computes ratios defensively', () => {
    expect(ratioPct(2, 8)).toBe(25)
    expect(ratioPct(9, 8)).toBe(100)
    expect(ratioPct(1, 0)).toBeNull()
    expect(ratioPct(null, 8)).toBeNull()
    expect(memoryPct(live('t'))).toBe(25)
    expect(diskPct(live('t'))).toBeNull()
    expect(memoryPct(null)).toBeNull()
  })
})

describe('countries', () => {
  it('builds flag emoji from ISO codes', () => {
    expect(countryFlag('fr')).toBe('🇫🇷')
    expect(countryFlag('US')).toBe('🇺🇸')
    expect(countryFlag('')).toBe('')
    expect(countryFlag('FRA')).toBe('')
  })

  it('names countries in the UI language', () => {
    expect(countryName('DE', 'en')).toBe('Germany')
    expect(countryName('DE', 'fr')).toBe('Allemagne')
    expect(countryName('??', 'en')).toBe('??')
  })
})

describe('formatCost', () => {
  it('formats cents in the asset currency', () => {
    expect(plain(formatCost(4999, 'EUR', 'en'))).toBe('€49.99')
    expect(plain(formatCost(4999, 'eur', 'fr'))).toBe('49,99 €')
    expect(formatCost(null, 'EUR')).toBeNull()
  })

  it('falls back for missing or unknown currencies', () => {
    expect(plain(formatCost(1000, '', 'en'))).toBe('10.00')
    expect(plain(formatCost(1000, 'credits', 'en'))).toBe('10.00 CREDITS')
  })
})

describe('misc', () => {
  it('secondaryHostname hides a hostname that repeats the name', () => {
    expect(secondaryHostname(makeAsset({ name: 'web', hostname: 'WEB' }))).toBeNull()
    expect(secondaryHostname(makeAsset({ name: 'web', hostname: 'web.example.net' }))).toBe(
      'web.example.net',
    )
    expect(secondaryHostname(makeAsset({ hostname: '  ' }))).toBeNull()
  })

  it('secondsSince handles missing and future timestamps', () => {
    const now = Date.parse('2026-01-01T01:00:00Z')
    expect(secondsSince('2026-01-01T00:00:00Z', now)).toBe(3600)
    expect(secondsSince('2026-01-01T02:00:00Z', now)).toBe(0)
    expect(secondsSince(null, now)).toBeNull()
    expect(secondsSince('nope', now)).toBeNull()
  })

  it('safeManagementUrl only accepts http(s)', () => {
    expect(safeManagementUrl(' https://ipmi.example.net ')).toBe('https://ipmi.example.net')
    expect(safeManagementUrl('javascript:alert(1)')).toBeNull()
    expect(safeManagementUrl('')).toBeNull()
  })
})
