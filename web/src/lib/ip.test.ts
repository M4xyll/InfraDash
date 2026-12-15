import { describe, expect, it } from 'vitest'

import { compareIPs, ipToBigInt, ipVersion, isCIDR, isIP, isIPv4, isIPv6 } from './ip'

describe('ip validation', () => {
  it.each(['0.0.0.0', '192.168.1.1', '255.255.255.255'])('accepts IPv4 %s', (ip) => {
    expect(isIPv4(ip)).toBe(true)
  })

  it.each(['256.0.0.1', '1.2.3', '01.2.3.4', '1.2.3.4.5', ' 1.2.3.4', ''])(
    'rejects IPv4 %j',
    (ip) => {
      expect(isIPv4(ip)).toBe(false)
    },
  )

  it.each([
    '::',
    '::1',
    '2001:db8::1',
    'fe80::1:2:3:4',
    '2001:0db8:0000:0000:0000:ff00:0042:8329',
    '::ffff:192.0.2.1',
  ])('accepts IPv6 %s', (ip) => {
    expect(isIPv6(ip)).toBe(true)
  })

  it.each(['2001:db8::1::2', '12345::', ':::', '2001:db8:0:0:0:0:0:0:1', 'gggg::'])(
    'rejects IPv6 %j',
    (ip) => {
      expect(isIPv6(ip)).toBe(false)
    },
  )

  it('detects versions', () => {
    expect(ipVersion('10.0.0.1')).toBe(4)
    expect(ipVersion('2001:db8::1')).toBe(6)
    expect(ipVersion('nope')).toBeNull()
    expect(isIP('10.0.0.1')).toBe(true)
  })

  it('validates CIDRs', () => {
    expect(isCIDR('10.0.0.0/8')).toBe(true)
    expect(isCIDR('2001:db8::/32')).toBe(true)
    expect(isCIDR('10.0.0.0/33')).toBe(false)
    expect(isCIDR('2001:db8::/129')).toBe(false)
    expect(isCIDR('10.0.0.0')).toBe(false)
    expect(isCIDR('10.0.0.0/08')).toBe(false)
  })
})

describe('ipToBigInt and compareIPs', () => {
  it('converts addresses', () => {
    expect(ipToBigInt('0.0.0.1')).toBe(1n)
    expect(ipToBigInt('1.0.0.0')).toBe(16777216n)
    expect(ipToBigInt('::1')).toBe(1n)
  })

  it('sorts numerically, IPv4 before IPv6, invalid last', () => {
    const sorted = ['10.0.0.10', 'garbage', '2001:db8::1', '10.0.0.9', '9.255.255.255'].sort(
      compareIPs,
    )
    expect(sorted).toEqual(['9.255.255.255', '10.0.0.9', '10.0.0.10', '2001:db8::1', 'garbage'])
  })

  it('orders CIDRs by network then prefix', () => {
    expect(['10.0.0.0/24', '10.0.0.0/16', '9.0.0.0/8'].sort(compareIPs)).toEqual([
      '9.0.0.0/8',
      '10.0.0.0/16',
      '10.0.0.0/24',
    ])
  })
})
