import { describe, expect, it } from 'vitest'

import { formatLatency, monitorEndpoint, uptimeTone } from './format'

describe('formatLatency', () => {
  it('formats with an adaptive precision', () => {
    expect(formatLatency(12.4)).toBe('12 ms')
    expect(formatLatency(4.25)).toBe('4.3 ms')
    expect(formatLatency(null)).toBe('—')
  })
})

describe('uptimeTone', () => {
  it('colours only shortfalls', () => {
    expect(uptimeTone(100)).toBe('neutral')
    expect(uptimeTone(99.2)).toBe('degraded')
    expect(uptimeTone(80)).toBe('down')
    expect(uptimeTone(null)).toBe('neutral')
  })
})

describe('monitorEndpoint', () => {
  it('appends the port of TCP monitors, bracketing IPv6', () => {
    expect(monitorEndpoint({ type: 'tcp', target: 'db.lan', port: 5432 })).toBe('db.lan:5432')
    expect(monitorEndpoint({ type: 'tcp', target: '2001:db8::1', port: 22 })).toBe(
      '[2001:db8::1]:22',
    )
    expect(monitorEndpoint({ type: 'http', target: 'https://x.io', port: null })).toBe(
      'https://x.io',
    )
  })
})
