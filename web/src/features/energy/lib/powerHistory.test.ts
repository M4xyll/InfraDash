import { describe, expect, it } from 'vitest'

import { powerStats, withGaps } from './powerHistory'

const at = (minute: number) => new Date(Date.UTC(2026, 11, 17, 10, minute)).toISOString()

describe('withGaps', () => {
  it('keeps a regular series as is', () => {
    const points = [0, 1, 2].map((m) => ({ ts: at(m), watts: 100 + m }))
    expect(withGaps({ step_seconds: 60, points })).toEqual(points)
  })

  it('inserts null points for missing steps', () => {
    const out = withGaps({
      step_seconds: 60,
      points: [
        { ts: at(0), watts: 100 },
        { ts: at(3), watts: 130 },
      ],
    })
    expect(out).toEqual([
      { ts: at(0), watts: 100 },
      { ts: at(1), watts: null },
      { ts: at(2), watts: null },
      { ts: at(3), watts: 130 },
    ])
  })

  it('tolerates jitter smaller than half a step', () => {
    const jittered = new Date(Date.parse(at(1)) + 20_000).toISOString()
    const out = withGaps({
      step_seconds: 60,
      points: [
        { ts: at(0), watts: 100 },
        { ts: jittered, watts: 110 },
      ],
    })
    expect(out).toHaveLength(2)
  })

  it('pads from the start of the range to the first reading', () => {
    const out = withGaps(
      { step_seconds: 60, points: [{ ts: at(5), watts: 100 }] },
      Date.parse(at(2)),
    )
    expect(out.map((p) => p.watts)).toEqual([null, null, null, 100])
    expect(out[0]?.ts).toBe(at(2))
  })

  it('drops unparsable timestamps and handles empty histories', () => {
    expect(withGaps({ step_seconds: 60, points: [] }, Date.parse(at(0)))).toEqual([])
    expect(
      withGaps({
        step_seconds: 60,
        points: [
          { ts: 'garbage', watts: 1 },
          { ts: at(0), watts: 2 },
        ],
      }),
    ).toEqual([{ ts: at(0), watts: 2 }])
  })

  it('bounds the number of synthetic points', () => {
    const out = withGaps(
      { step_seconds: 1, points: [{ ts: at(59), watts: 1 }] },
      Date.parse(at(0)) - 86_400_000,
    )
    expect(out.length).toBeLessThanOrEqual(2001)
  })
})

describe('powerStats', () => {
  it('ignores gaps', () => {
    expect(powerStats([{ watts: 100 }, { watts: null }, { watts: 300 }])).toEqual({
      average: 200,
      peak: 300,
      min: 100,
    })
    expect(powerStats([{ watts: null }])).toEqual({ average: null, peak: null, min: null })
  })
})
