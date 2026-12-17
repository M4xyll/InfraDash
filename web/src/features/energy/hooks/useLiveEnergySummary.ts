import { useQueryClient } from '@tanstack/react-query'
import { useMemo, useState } from 'react'

import type { EnergySource } from '@/api/types'
import { useRealtimeTypedEvent } from '@/lib/realtime'

import { energyKeys, useEnergySummary } from '../api'
import { addReading, mergeLiveReadings, type LiveReadings } from '../lib/liveReadings'

/**
 * The energy summary (polled every 30 s) with the live watts patched from
 * `energy.reading` events in between. A server's own source, when cached
 * (its Energy tab), gets the reading too so its card stays current.
 */
export function useLiveEnergySummary() {
  const query = useEnergySummary()
  const queryClient = useQueryClient()
  const [readings, setReadings] = useState<LiveReadings>(() => new Map())

  useRealtimeTypedEvent('energy.reading', 'energy', (reading) => {
    setReadings((prev) => addReading(prev, reading))
    if (!reading || typeof reading.asset_id !== 'string') return
    queryClient.setQueryData<EnergySource | null>(energyKeys.source(reading.asset_id), (source) => {
      if (!source) return source
      const known = source.last_reading_at ? Date.parse(source.last_reading_at) : Number.NaN
      if (Number.isFinite(known) && known >= Date.parse(reading.ts)) return source
      return {
        ...source,
        last_watts: reading.watts,
        last_reading_at: reading.ts,
        status: source.enabled ? 'ok' : source.status,
        last_error: source.enabled ? '' : source.last_error,
      }
    })
  })

  const data = useMemo(
    () => (query.data ? mergeLiveReadings(query.data, readings) : undefined),
    [query.data, readings],
  )
  return { query, data }
}
