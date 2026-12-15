import { describe, expect, it } from 'vitest'

import { eventDurationSeconds, formatDetails } from './details'

describe('formatDetails', () => {
  it('returns null for missing or empty details', () => {
    expect(formatDetails(null)).toBeNull()
    expect(formatDetails({})).toBeNull()
  })

  it('pretty-prints with sorted keys, nested objects included', () => {
    expect(formatDetails({ b: 1, a: { d: [2, { z: 1, y: 2 }], c: null } })).toBe(
      [
        '{',
        '  "a": {',
        '    "c": null,',
        '    "d": [',
        '      2,',
        '      {',
        '        "y": 2,',
        '        "z": 1',
        '      }',
        '    ]',
        '  },',
        '  "b": 1',
        '}',
      ].join('\n'),
    )
  })

  it('stringifies bigint values instead of throwing', () => {
    expect(formatDetails({ n: BigInt(10) })).toBe('{\n  "n": "10"\n}')
  })
})

describe('eventDurationSeconds', () => {
  const now = Date.parse('2026-12-15T12:10:00Z')
  it('ticks for active events and trusts the server for ended ones', () => {
    expect(
      eventDurationSeconds(
        {
          status: 'active',
          started_at: '2026-12-15T12:00:00Z',
          ended_at: null,
          duration_seconds: 30,
        },
        now,
      ),
    ).toBe(600)
    expect(
      eventDurationSeconds(
        {
          status: 'ended',
          started_at: '2026-12-15T12:00:00Z',
          ended_at: '2026-12-15T12:01:00Z',
          duration_seconds: 60,
        },
        now,
      ),
    ).toBe(60)
  })
})
