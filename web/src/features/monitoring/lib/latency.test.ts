import { describe, expect, it } from 'vitest'

import type { MonitorResult } from '@/api/types'

import { latencyDecimals, latencyStats, toLatencySeries } from './latency'

const result = (ts: string, ok: boolean, latency_ms: number | null): MonitorResult => ({
  ts,
  ok,
  latency_ms,
  error: ok ? '' : 'timeout',
})

describe('toLatencySeries', () => {
  it('keeps passing latencies and turns failures into gaps', () => {
    expect(
      toLatencySeries([
        result('2026-12-15T10:00:00Z', true, 12.5),
        result('2026-12-15T10:01:00Z', false, 5000),
        result('2026-12-15T10:02:00Z', true, null),
      ]),
    ).toEqual([
      { ts: '2026-12-15T10:00:00Z', latency: 12.5 },
      { ts: '2026-12-15T10:01:00Z', latency: null },
      { ts: '2026-12-15T10:02:00Z', latency: null },
    ])
  })
})

describe('latencyStats', () => {
  it('returns nulls without passing checks', () => {
    expect(latencyStats([result('2026-12-15T10:00:00Z', false, 100)])).toEqual({
      min: null,
      max: null,
      p95: null,
      count: 0,
    })
  })

  it('computes min, max and the nearest-rank 95th percentile', () => {
    const points = Array.from({ length: 20 }, (_, i) =>
      result(`2026-12-15T10:${String(i).padStart(2, '0')}:00Z`, true, i + 1),
    )
    points.push(result('2026-12-15T10:30:00Z', false, 9000))
    expect(latencyStats(points)).toEqual({ min: 1, max: 20, p95: 19, count: 20 })
  })
})

describe('latencyDecimals', () => {
  it('adapts precision to the magnitude', () => {
    expect(latencyDecimals(0.42)).toBe(2)
    expect(latencyDecimals(4.2)).toBe(1)
    expect(latencyDecimals(42)).toBe(0)
    expect(latencyDecimals(null)).toBe(0)
  })
})
