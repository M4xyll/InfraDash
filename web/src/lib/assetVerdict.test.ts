import { describe, expect, it } from 'vitest'

import { assetVerdict, monitoredOnly } from './assetVerdict'

describe('assetVerdict', () => {
  it('is all-clear only when every asset is up', () => {
    expect(assetVerdict({ up: 8 }, 8)).toEqual({ kind: 'allUp', total: 8 })
    expect(assetVerdict({ up: 3, down: 0, degraded: 0, unknown: 0, maintenance: 0 }, 3).kind).toBe(
      'allUp',
    )
  })

  it('lists unknown assets instead of claiming all up', () => {
    // The reported bug: 1 server up, 7 never reported, nothing down.
    const v = assetVerdict({ up: 1, down: 0, degraded: 0, unknown: 7, maintenance: 0 }, 8)
    expect(v).toEqual({
      kind: 'notAllUp',
      total: 8,
      up: 1,
      parts: [{ status: 'unknown', count: 7 }],
      worst: { status: 'unknown', count: 7 },
    })
  })

  it('lists every non-up status present, worst first', () => {
    const v = assetVerdict({ up: 2, maintenance: 1, unknown: 3, degraded: 2, down: 1 }, 9)
    expect(v.kind).toBe('notAllUp')
    if (v.kind !== 'notAllUp') return
    expect(v.parts.map((p) => p.status)).toEqual(['down', 'degraded', 'unknown', 'maintenance'])
    expect(v.worst).toEqual({ status: 'down', count: 1 })
  })

  it('does not count maintenance as up', () => {
    const v = assetVerdict({ up: 4, maintenance: 1 }, 5)
    expect(v.kind === 'notAllUp' && v.parts).toEqual([{ status: 'maintenance', count: 1 }])
  })

  it('treats assets missing from the counts as unknown', () => {
    const v = assetVerdict({ up: 4 }, 6)
    expect(v.kind === 'notAllUp' && v.parts).toEqual([{ status: 'unknown', count: 2 }])
    const mixed = assetVerdict({ up: 1, unknown: 1 }, 4)
    expect(mixed.kind === 'notAllUp' && mixed.parts).toEqual([{ status: 'unknown', count: 3 }])
  })

  it('reports an empty group as its own state', () => {
    expect(assetVerdict({}, 0)).toEqual({ kind: 'empty' })
    expect(assetVerdict({ up: Number.NaN, down: -2 }, Number.POSITIVE_INFINITY)).toEqual({
      kind: 'empty',
    })
  })

  it('trusts the counts when the total is smaller than their sum', () => {
    expect(assetVerdict({ up: 3 }, 0)).toEqual({ kind: 'allUp', total: 3 })
    const v = assetVerdict({ up: 2, down: 1 }, 1)
    expect(v.kind === 'notAllUp' && v.total).toBe(3)
  })

  it('never claims all up from estimated counts', () => {
    expect(assetVerdict({ up: 5 }, 5, { exact: false })).toEqual({ kind: 'noOutage', total: 5 })
    expect(assetVerdict({ up: 5 }, 5, { exact: true }).kind).toBe('allUp')
    // Problems found in estimated counts are still listed.
    expect(assetVerdict({ up: 4, unknown: 1 }, 5, { exact: false }).kind).toBe('notAllUp')
  })
})

describe('monitoredOnly', () => {
  it('leaves unmonitored assets out of the counts and the total', () => {
    const m = monitoredOnly({ up: 15, monitoring_off: 5 }, 20)
    expect(m).toEqual({ counts: { up: 15, monitoring_off: 0 }, total: 15, unmonitored: 5 })
    // An all-up monitored fleet stays all up whatever is unmonitored.
    expect(assetVerdict(m.counts, m.total)).toEqual({ kind: 'allUp', total: 15 })
  })

  it('keeps the real problems of the monitored assets', () => {
    const m = monitoredOnly({ up: 3, down: 1, monitoring_off: 2 }, 6)
    const v = assetVerdict(m.counts, m.total)
    expect(v.kind === 'notAllUp' && v.parts).toEqual([{ status: 'down', count: 1 }])
  })

  it('leaves nothing out when no asset is monitored', () => {
    expect(monitoredOnly({ monitoring_off: 4 }, 4)).toEqual({
      counts: { monitoring_off: 4 },
      total: 4,
      unmonitored: 0,
    })
    expect(monitoredOnly({}, 0).total).toBe(0)
  })
})
