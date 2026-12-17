import type { EnergyReading, EnergyServer, EnergySummary, Money } from '@/api/types'

/**
 * Live power between two summary refreshes. `energy.reading` events arrive
 * about once a minute per server; refetching the whole summary on each of
 * them would cost one report query per reading, so the summary is polled
 * every 30 s and the readings only patch the live watts in between.
 */

/** Latest pushed reading of a server. */
export interface LiveReading {
  watts: number
  /** RFC 3339, as pushed. */
  ts: string
  /** Parsed `ts`, for comparisons. */
  at: number
}

export type LiveReadings = ReadonlyMap<string, LiveReading>

/**
 * Records a pushed reading. Only a newer reading replaces the one known for
 * the server (events may arrive out of order after a reconnection); the
 * same map is returned when nothing changes, so React skips the render.
 */
export function addReading(readings: LiveReadings, reading: EnergyReading): LiveReadings {
  if (!reading || typeof reading.asset_id !== 'string') return readings
  if (typeof reading.watts !== 'number' || !Number.isFinite(reading.watts)) return readings
  const at = Date.parse(reading.ts)
  if (!Number.isFinite(at)) return readings
  const current = readings.get(reading.asset_id)
  if (current && current.at >= at) return readings
  const next = new Map(readings)
  next.set(reading.asset_id, { watts: reading.watts, ts: reading.ts, at })
  return next
}

const round = (value: number, decimals: number) => {
  const p = 10 ** decimals
  return Math.round(value * p) / p
}

/**
 * A summary row with a pushed reading applied, or the row itself when the
 * summary already knows that reading or a later one.
 */
function patchServer(row: EnergyServer, reading: LiveReading | undefined): EnergyServer {
  if (!reading) return row
  const known = row.source?.last_reading_at ? Date.parse(row.source.last_reading_at) : Number.NaN
  if (Number.isFinite(known) && known >= reading.at) return row
  const tariff = row.tariff
  const costPerHour: Money | null = tariff
    ? {
        currency: tariff.currency,
        amount: round((reading.watts / 1000) * tariff.price_per_kwh, 4),
      }
    : row.cost_per_hour
  return {
    ...row,
    watts: reading.watts,
    cost_per_hour: costPerHour,
    source: row.source
      ? {
          ...row.source,
          last_reading_at: reading.ts,
          // A successful poll is what produced the event.
          status: row.source.status === 'disabled' ? 'disabled' : 'ok',
          last_error: '',
        }
      : row.source,
  }
}

/**
 * The summary with the pushed readings applied: newer readings replace the
 * rows' live watts, cost per hour and status, then the live totals are
 * recomputed from the rows (every source has a row). Without any applicable reading the summary is returned as
 * is, so the server's own totals stay authoritative.
 */
export function mergeLiveReadings(summary: EnergySummary, readings: LiveReadings): EnergySummary {
  if (readings.size === 0) return summary
  let changed = false
  const servers = summary.servers.map((row) => {
    const next = patchServer(row, readings.get(row.asset.id))
    if (next !== row) changed = true
    return next
  })
  if (!changed) return summary

  let watts = 0
  let reporting = 0
  let errors = 0
  const perHour = new Map<string, number>()
  for (const row of servers) {
    if (row.watts !== null) {
      watts += row.watts
      reporting++
    }
    if (row.source?.status === 'error') errors++
    if (row.cost_per_hour) {
      const c = row.cost_per_hour
      perHour.set(c.currency, (perHour.get(c.currency) ?? 0) + c.amount)
    }
  }
  const costs = summary.costs.map((c) => ({
    ...c,
    cost_per_hour: round(perHour.get(c.currency) ?? 0, 4),
  }))
  for (const [currency, amount] of perHour) {
    if (costs.some((c) => c.currency === currency)) continue
    costs.push({
      currency,
      cost_per_hour: round(amount, 4),
      month_to_date: 0,
      forecast: 0,
      last_month: 0,
    })
  }
  costs.sort((a, b) => a.currency.localeCompare(b.currency))
  return {
    ...summary,
    live: { ...summary.live, watts: round(watts, 1), servers_reporting: reporting, errors },
    costs,
    servers,
  }
}
