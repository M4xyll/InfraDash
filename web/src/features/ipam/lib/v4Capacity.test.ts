import { describe, expect, it } from 'vitest'

import type { Subnet } from '@/api/types'

import { v4Capacity } from './v4Capacity'

type Row = Parameters<typeof v4Capacity>[0][number]

const subnet = (cidr: string, free: string, over: Partial<Row> = {}): Row => ({
  cidr,
  version: cidr.includes(':') ? 6 : 4,
  parent_subnet_id: null,
  usage: {
    size: '0',
    assigned: 0,
    reserved: 0,
    dhcp: 0,
    deprecated: 0,
    free,
    utilization_pct: 0,
  } satisfies Subnet['usage'],
  ...over,
})

describe('v4Capacity', () => {
  it('counts the usable size, not the raw prefix size', () => {
    // 256 + 256 + 128 + 16 = 656 raw addresses, 648 usable ones: the IPAM
    // page must read "630 free of 648", like the dashboard's "18 of 648".
    const capacity = v4Capacity([
      subnet('10.0.0.0/24', '250'),
      subnet('10.0.1.0/24', '240'),
      subnet('10.0.2.0/25', '126'),
      subnet('10.0.3.0/28', '14'),
    ])
    expect(capacity).toEqual({ usable: 648n, free: 630n, used: 18n })
  })

  it('applies the point-to-point and host-route rules', () => {
    expect(v4Capacity([subnet('192.0.2.0/31', '2'), subnet('192.0.2.9/32', '0')])).toEqual({
      usable: 3n,
      free: 2n,
      used: 1n,
    })
  })

  it('skips nested subnets and IPv6', () => {
    const capacity = v4Capacity([
      subnet('10.0.0.0/16', '65000'),
      subnet('10.0.1.0/24', '200', { parent_subnet_id: 'parent' }),
      subnet('2001:db8::/64', '18446744073709551614'),
    ])
    expect(capacity).toEqual({ usable: 65534n, free: 65000n, used: 534n })
  })

  it('never reports more free addresses than usable ones', () => {
    expect(v4Capacity([subnet('10.0.0.0/30', '9')])).toEqual({ usable: 2n, free: 2n, used: 0n })
  })

  it('excludes the not-ours space of subnets owning ranges', () => {
    // A /24 where we only own 10 addresses: the 244 others are not ours, so
    // "in use" is 1 (the recorded row inside the range), not 1 + 244.
    const capacity = v4Capacity([
      subnet('10.9.0.0/24', '9', {
        usage: {
          size: '256',
          assigned: 1,
          reserved: 0,
          dhcp: 0,
          deprecated: 0,
          free: '9',
          utilization_pct: 10,
          not_ours: '244',
        } satisfies Subnet['usage'],
      }),
    ])
    expect(capacity).toEqual({ usable: 10n, free: 9n, used: 1n })
  })

  it('is zero without IPv4 subnets and ignores malformed CIDRs', () => {
    expect(v4Capacity([])).toEqual({ usable: 0n, free: 0n, used: 0n })
    expect(v4Capacity([subnet('not-a-cidr', '5', { version: 4 })])).toEqual({
      usable: 0n,
      free: 0n,
      used: 0n,
    })
  })
})
