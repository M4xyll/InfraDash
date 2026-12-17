import { describe, expect, it } from 'vitest'

import type { EnergyServer, EnergySummary } from '@/api/types'

import { addReading, mergeLiveReadings, type LiveReadings } from './liveReadings'

const A = '11111111-1111-4111-8111-111111111111'
const B = '22222222-2222-4222-8222-222222222222'

function server(id: string, overrides: Partial<EnergyServer> = {}): EnergyServer {
  return {
    asset: { id, kind: 'server', name: id === A ? 'alpha' : 'beta', status: 'up' },
    location: null,
    source: {
      type: 'redfish',
      enabled: true,
      status: 'ok',
      last_error: '',
      last_reading_at: '2026-12-17T10:00:00Z',
      poll_interval_seconds: 60,
    },
    watts: 100,
    avg_watts_24h: 100,
    month_to_date_kwh: 10,
    forecast_kwh: 20,
    last_month_kwh: 30,
    coverage_pct: 100,
    tariff: {
      id: 't',
      currency: 'EUR',
      price_per_kwh: 0.2,
      location: null,
    },
    cost_per_hour: { currency: 'EUR', amount: 0.02 },
    month_to_date_cost: [],
    forecast_cost: [],
    last_month_cost: [],
    ...overrides,
  }
}

function summary(servers: EnergyServer[]): EnergySummary {
  return {
    generated_at: '2026-12-17T10:00:30Z',
    month: { start: '2026-12-01T00:00:00Z', end: '2027-01-01T00:00:00Z', elapsed_pct: 53 },
    live: { watts: 200, servers_reporting: 2, servers_configured: 2, errors: 0 },
    energy: {
      month_to_date_kwh: 20,
      forecast_kwh: 40,
      last_month_kwh: 60,
      uncosted_month_to_date_kwh: 0,
    },
    costs: [
      { currency: 'EUR', cost_per_hour: 0.04, month_to_date: 4, forecast: 8, last_month: 12 },
    ],
    servers,
  }
}

const empty: LiveReadings = new Map()

describe('addReading', () => {
  it('records a reading and keeps only the newest per server', () => {
    const one = addReading(empty, { asset_id: A, ts: '2026-12-17T10:01:00Z', watts: 150 })
    expect(one.get(A)).toMatchObject({ watts: 150, ts: '2026-12-17T10:01:00Z' })
    const older = addReading(one, { asset_id: A, ts: '2026-12-17T10:00:30Z', watts: 90 })
    expect(older).toBe(one)
    const same = addReading(one, { asset_id: A, ts: '2026-12-17T10:01:00Z', watts: 90 })
    expect(same).toBe(one)
    const newer = addReading(one, { asset_id: A, ts: '2026-12-17T10:02:00Z', watts: 160 })
    expect(newer.get(A)?.watts).toBe(160)
    expect(one.get(A)?.watts).toBe(150)
  })

  it('ignores malformed payloads', () => {
    expect(addReading(empty, { asset_id: A, ts: 'nope', watts: 1 })).toBe(empty)
    expect(addReading(empty, { asset_id: A, ts: '2026-12-17T10:00:00Z', watts: Number.NaN })).toBe(
      empty,
    )
    // Realtime payloads are untrusted JSON.
    expect(addReading(empty, null as never)).toBe(empty)
  })
})

describe('mergeLiveReadings', () => {
  it('returns the summary itself without applicable readings', () => {
    const s = summary([server(A), server(B)])
    expect(mergeLiveReadings(s, empty)).toBe(s)
    const stale = addReading(empty, { asset_id: A, ts: '2026-12-17T09:59:00Z', watts: 999 })
    expect(mergeLiveReadings(s, stale)).toBe(s)
    const unknown = addReading(empty, {
      asset_id: '33333333-3333-4333-8333-333333333333',
      ts: '2026-12-17T10:05:00Z',
      watts: 999,
    })
    expect(mergeLiveReadings(s, unknown)).toBe(s)
  })

  it('patches the row and recomputes the live totals', () => {
    const s = summary([
      server(A),
      server(B, {
        watts: null,
        cost_per_hour: null,
        source: {
          type: 'ipmi',
          enabled: true,
          status: 'error',
          last_error: 'timeout',
          last_reading_at: null,
          poll_interval_seconds: 60,
        },
      }),
    ])
    s.live = { watts: 100, servers_reporting: 1, servers_configured: 2, errors: 1 }
    const readings = addReading(empty, { asset_id: B, ts: '2026-12-17T10:01:00Z', watts: 250.25 })
    const merged = mergeLiveReadings(s, readings)

    const row = merged.servers[1]
    expect(row?.watts).toBe(250.25)
    expect(row?.cost_per_hour).toEqual({ currency: 'EUR', amount: 0.0501 })
    expect(row?.source).toMatchObject({
      status: 'ok',
      last_error: '',
      last_reading_at: '2026-12-17T10:01:00Z',
    })
    expect(merged.servers[0]).toBe(s.servers[0])
    expect(merged.live).toEqual({
      watts: 350.3,
      servers_reporting: 2,
      servers_configured: 2,
      errors: 0,
    })
    expect(merged.costs).toEqual([
      { currency: 'EUR', cost_per_hour: 0.0701, month_to_date: 4, forecast: 8, last_month: 12 },
    ])
    expect(merged.energy).toBe(s.energy)
  })

  it('keeps a paused source paused and adds new currencies in order', () => {
    const s = summary([
      server(A, {
        tariff: { id: 'u', currency: 'USD', price_per_kwh: 0.1, location: null },
        cost_per_hour: null,
        source: {
          type: 'manual',
          enabled: false,
          status: 'disabled',
          last_error: '',
          last_reading_at: null,
          poll_interval_seconds: 60,
        },
      }),
      server(B),
    ])
    const merged = mergeLiveReadings(
      s,
      addReading(empty, { asset_id: A, ts: '2026-12-17T10:01:00Z', watts: 500 }),
    )
    expect(merged.servers[0]?.source?.status).toBe('disabled')
    expect(merged.costs.map((c) => [c.currency, c.cost_per_hour])).toEqual([
      ['EUR', 0.02],
      ['USD', 0.05],
    ])
    expect(merged.costs[1]).toMatchObject({ month_to_date: 0, forecast: 0, last_month: 0 })
  })

  it('keeps the previous cost per hour when no tariff applies', () => {
    const s = summary([server(A, { tariff: null, cost_per_hour: null })])
    const merged = mergeLiveReadings(
      s,
      addReading(empty, { asset_id: A, ts: '2026-12-17T10:01:00Z', watts: 80 }),
    )
    expect(merged.servers[0]?.cost_per_hour).toBeNull()
    expect(merged.costs[0]?.cost_per_hour).toBe(0)
    expect(merged.live.watts).toBe(80)
  })
})
