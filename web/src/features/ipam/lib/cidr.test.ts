import { describe, expect, it } from 'vitest'

import {
  addressAt,
  cidrContains,
  formatIPv4,
  formatIPv6,
  lastOctet,
  parseAddress,
  parseCidr,
  suggestGateway,
} from './cidr'

const v6 = (text: string) => {
  const parsed = parseAddress(text)
  if (!parsed) throw new Error(`invalid ${text}`)
  return parsed.value
}

describe('parseAddress', () => {
  it('parses both families', () => {
    expect(parseAddress('10.0.0.1')).toEqual({ version: 4, value: 167772161n })
    expect(parseAddress('::1')).toEqual({ version: 6, value: 1n })
    expect(parseAddress(' 192.168.1.1 ')?.version).toBe(4)
  })

  it('rejects garbage', () => {
    expect(parseAddress('10.0.0.256')).toBeNull()
    expect(parseAddress('10.0.0.1/24')).toBeNull()
    expect(parseAddress('fe80:::1')).toBeNull()
    expect(parseAddress('')).toBeNull()
  })
})

describe('formatIPv4', () => {
  it('round-trips', () => {
    expect(formatIPv4(0n)).toBe('0.0.0.0')
    expect(formatIPv4(0xffffffffn)).toBe('255.255.255.255')
    expect(formatIPv4(167772161n)).toBe('10.0.0.1')
  })
})

describe('formatIPv6 (RFC 5952)', () => {
  it('compresses the longest zero run', () => {
    expect(formatIPv6(v6('2001:0db8:0000:0000:0000:0000:0000:0001'))).toBe('2001:db8::1')
    expect(formatIPv6(0n)).toBe('::')
    expect(formatIPv6(1n)).toBe('::1')
    expect(formatIPv6(v6('2001:db8:0:0:1:0:0:1'))).toBe('2001:db8::1:0:0:1')
  })

  it('never compresses a single zero hextet', () => {
    expect(formatIPv6(v6('2001:db8:0:1:1:1:1:1'))).toBe('2001:db8:0:1:1:1:1:1')
  })

  it('prefers the leftmost run on ties and lower-cases', () => {
    expect(formatIPv6(v6('2001:0:0:1:0:0:1:ABCD'))).toBe('2001::1:0:0:1:abcd')
  })

  it('handles trailing runs', () => {
    expect(formatIPv6(v6('fe80::'))).toBe('fe80::')
    expect(formatIPv6(v6('2001:db8:1::'))).toBe('2001:db8:1::')
  })
})

describe('parseCidr IPv4', () => {
  it('computes a /24', () => {
    const info = parseCidr('192.168.10.0/24')
    expect(info).not.toBeNull()
    if (!info) return
    expect(info.version).toBe(4)
    expect(formatIPv4(info.network)).toBe('192.168.10.0')
    expect(info.broadcast === null ? null : formatIPv4(info.broadcast)).toBe('192.168.10.255')
    expect(formatIPv4(info.firstUsable)).toBe('192.168.10.1')
    expect(formatIPv4(info.lastUsable)).toBe('192.168.10.254')
    expect(info.size).toBe(256n)
    expect(info.usable).toBe(254n)
    expect(info.isNetworkAddress).toBe(true)
    expect(info.normalized).toBe('192.168.10.0/24')
  })

  it('normalises host bits', () => {
    const info = parseCidr('10.1.2.77/22')
    expect(info?.normalized).toBe('10.1.0.0/22')
    expect(info?.isNetworkAddress).toBe(false)
    expect(info?.size).toBe(1024n)
  })

  it('handles /31 and /32', () => {
    const p2p = parseCidr('203.0.113.4/31')
    expect(p2p?.broadcast).toBeNull()
    expect(p2p?.usable).toBe(2n)
    const host = parseCidr('203.0.113.9/32')
    expect(host?.usable).toBe(1n)
    expect(host && formatIPv4(host.firstUsable)).toBe('203.0.113.9')
  })

  it('handles /0 and /8 without overflow', () => {
    expect(parseCidr('0.0.0.0/0')?.size).toBe(4294967296n)
    expect(parseCidr('10.0.0.0/8')?.usable).toBe(16777214n)
  })

  it('rejects invalid prefixes', () => {
    expect(parseCidr('10.0.0.0/33')).toBeNull()
    expect(parseCidr('10.0.0.0/024')).toBeNull()
    expect(parseCidr('10.0.0.0')).toBeNull()
    expect(parseCidr('10.0.0/24')).toBeNull()
  })
})

describe('parseCidr IPv6 (BigInt)', () => {
  it('computes a /64', () => {
    const info = parseCidr('2001:db8:abcd:12::/64')
    expect(info).not.toBeNull()
    if (!info) return
    expect(info.version).toBe(6)
    expect(info.broadcast).toBeNull()
    expect(info.size).toBe(18446744073709551616n)
    expect(formatIPv6(info.firstUsable)).toBe('2001:db8:abcd:12::1')
    expect(formatIPv6(info.lastUsable)).toBe('2001:db8:abcd:12:ffff:ffff:ffff:ffff')
    expect(info.usable).toBe(18446744073709551615n)
  })

  it('normalises and handles huge prefixes exactly', () => {
    const info = parseCidr('2001:db8:1:2:3:4:5:6/32')
    expect(info?.normalized).toBe('2001:db8::/32')
    expect(info?.size).toBe(2n ** 96n)
    expect(parseCidr('::/0')?.size).toBe(2n ** 128n)
  })

  it('handles /127 and /128', () => {
    expect(parseCidr('2001:db8::/127')?.usable).toBe(2n)
    const host = parseCidr('2001:db8::7/128')
    expect(host?.usable).toBe(1n)
    expect(host && formatIPv6(host.firstUsable)).toBe('2001:db8::7')
  })

  it('rejects prefixes above 128', () => {
    expect(parseCidr('2001:db8::/129')).toBeNull()
  })
})

describe('helpers', () => {
  it('checks containment per family', () => {
    const info = parseCidr('10.0.0.0/30')
    if (!info) throw new Error('parse failed')
    expect(cidrContains(info, '10.0.0.3')).toBe(true)
    expect(cidrContains(info, '10.0.0.4')).toBe(false)
    expect(cidrContains(info, '::1')).toBe(false)
  })

  it('suggests the first usable address as gateway', () => {
    const v4 = parseCidr('172.16.5.0/24')
    const v6info = parseCidr('2001:db8:5::/48')
    if (!v4 || !v6info) throw new Error('parse failed')
    expect(suggestGateway(v4)).toBe('172.16.5.1')
    expect(suggestGateway(v6info)).toBe('2001:db8:5::1')
  })

  it('indexes addresses from the network', () => {
    const info = parseCidr('10.0.0.0/16')
    if (!info) throw new Error('parse failed')
    expect(addressAt(info, 256)).toBe('10.0.1.0')
    expect(addressAt(info, 65535n)).toBe('10.0.255.255')
  })

  it('extracts the last octet', () => {
    expect(lastOctet('10.0.0.37')).toBe('37')
    expect(lastOctet('::1')).toBe('::1')
  })
})
