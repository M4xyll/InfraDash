import { describe, expect, it } from 'vitest'

import {
  defaultQuickMonitor,
  quickMonitorSchema,
  targetForType,
  toMonitorRequest,
} from './monitorForm'

const asset = { name: 'web-01', primary_ip: '203.0.113.7', hostname: 'web-01.example.net' }

describe('quick monitor defaults', () => {
  it('pings the primary IP every minute', () => {
    expect(defaultQuickMonitor(asset, 'Ping web-01')).toEqual({
      name: 'Ping web-01',
      type: 'icmp',
      target: '203.0.113.7',
      port: null,
      interval_seconds: 60,
    })
  })

  it('falls back to the hostname without an IP', () => {
    expect(defaultQuickMonitor({ ...asset, primary_ip: null }, 'x').target).toBe(
      'web-01.example.net',
    )
  })

  it('suggests URLs for HTTP checks, bracketing IPv6', () => {
    expect(targetForType('http', asset)).toBe('http://203.0.113.7')
    expect(targetForType('http', { primary_ip: '2001:db8::1', hostname: '' })).toBe(
      'http://[2001:db8::1]',
    )
    expect(targetForType('tcp', asset)).toBe('203.0.113.7')
    expect(targetForType('http', { primary_ip: null, hostname: '' })).toBe('')
  })
})

describe('quickMonitorSchema', () => {
  const valid = defaultQuickMonitor(asset, 'Ping')

  it('accepts the defaults', () => {
    expect(quickMonitorSchema.safeParse(valid).success).toBe(true)
  })

  it('requires a port for TCP', () => {
    const r = quickMonitorSchema.safeParse({ ...valid, type: 'tcp' })
    expect(r.success).toBe(false)
    expect(r.error?.issues[0]?.path).toEqual(['port'])
    expect(quickMonitorSchema.safeParse({ ...valid, type: 'tcp', port: 22 }).success).toBe(true)
  })

  it('requires an http(s) URL for HTTP and a bare host otherwise', () => {
    expect(quickMonitorSchema.safeParse({ ...valid, type: 'http' }).success).toBe(false)
    expect(
      quickMonitorSchema.safeParse({ ...valid, type: 'http', target: 'https://x.example/health' })
        .success,
    ).toBe(true)
    expect(quickMonitorSchema.safeParse({ ...valid, target: 'https://x.example' }).success).toBe(
      false,
    )
  })
})

describe('toMonitorRequest', () => {
  it('binds the asset and drops the port when not TCP', () => {
    const v = quickMonitorSchema.parse({ ...defaultQuickMonitor(asset, 'Ping'), port: 80 })
    expect(toMonitorRequest('a1', v)).toEqual({
      asset_id: 'a1',
      name: 'Ping',
      type: 'icmp',
      target: '203.0.113.7',
      port: null,
      interval_seconds: 60,
      enabled: true,
    })
  })
})
