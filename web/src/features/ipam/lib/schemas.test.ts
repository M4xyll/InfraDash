import { describe, expect, it } from 'vitest'

import {
  addressDefaults,
  addressSchema,
  allocateSchema,
  ALLOCATE_DEFAULTS,
  fromLocalInput,
  toCreateAddressRequest,
  toLocalInput,
  toUpdateAddressRequest,
} from './addressSchema'
import {
  subnetDefaults,
  subnetSchema,
  toCreateSubnetRequest,
  toUpdateSubnetRequest,
} from './subnetSchema'

const ASSET = '4f1c2b9e-8a7d-4c3b-9e2f-1a2b3c4d5e6f'

const messages = (result: {
  success: boolean
  error?: { issues: { path: PropertyKey[]; message: string }[] }
}) => Object.fromEntries((result.error?.issues ?? []).map((i) => [i.path.join('.'), i.message]))

describe('subnetSchema', () => {
  const base = { ...subnetDefaults(), cidr: '10.0.0.7/24' }

  it('accepts a valid subnet and normalises the CIDR in the request', () => {
    const parsed = subnetSchema.parse({ ...base, gateway: '10.0.0.1', dns_servers: ['1.1.1.1'] })
    expect(toCreateSubnetRequest(parsed)).toMatchObject({
      cidr: '10.0.0.0/24',
      gateway: '10.0.0.1',
      dns_servers: ['1.1.1.1'],
      vlan_id: null,
    })
  })

  it('maps an empty gateway to null and omits the cidr on update', () => {
    const parsed = subnetSchema.parse(base)
    const body = toUpdateSubnetRequest(parsed)
    expect(body.gateway).toBeNull()
    expect('cidr' in body).toBe(false)
  })

  it('rejects invalid or too-wide networks', () => {
    expect(messages(subnetSchema.safeParse({ ...base, cidr: '10.0.0.0/33' }))).toEqual({
      cidr: 'common:validation.cidr',
    })
    expect(messages(subnetSchema.safeParse({ ...base, cidr: '10.0.0.0/7' }))).toEqual({
      cidr: 'ipam:form.errors.prefixV4',
    })
    expect(messages(subnetSchema.safeParse({ ...base, cidr: '2001:db8::/31' }))).toEqual({
      cidr: 'ipam:form.errors.prefixV6',
    })
    expect(subnetSchema.safeParse({ ...base, cidr: '2001:db8::/32' }).success).toBe(true)
  })

  it('checks the gateway, VLAN and DNS servers', () => {
    expect(messages(subnetSchema.safeParse({ ...base, gateway: '10.0.1.1' }))).toEqual({
      gateway: 'ipam:form.errors.gatewayOutside',
    })
    expect(messages(subnetSchema.safeParse({ ...base, gateway: 'router' }))).toEqual({
      gateway: 'common:validation.ip',
    })
    expect(messages(subnetSchema.safeParse({ ...base, vlan_id: 4095 }))).toEqual({
      vlan_id: 'common:validation.tooLarge',
    })
    expect(messages(subnetSchema.safeParse({ ...base, dns_servers: ['1.1.1.1', 'dns'] }))).toEqual({
      dns_servers: 'ipam:form.errors.dns',
    })
  })
})

describe('addressSchema', () => {
  const base = addressDefaults(null, { address: '10.0.0.5' })

  it('requires an asset for assignments and primary addresses', () => {
    expect(messages(addressSchema.safeParse(base))).toEqual({
      asset_id: 'ipam:address.errors.assetRequired',
    })
    expect(
      messages(addressSchema.safeParse({ ...base, status: 'reserved', is_primary: true })),
    ).toEqual({ is_primary: 'ipam:address.errors.primaryNeedsAsset' })
    expect(addressSchema.safeParse({ ...base, status: 'reserved' }).success).toBe(true)
  })

  it('validates address, MAC and DNS name', () => {
    const ok = { ...base, asset_id: ASSET }
    expect(messages(addressSchema.safeParse({ ...ok, address: '10.0.0.300' }))).toEqual({
      address: 'common:validation.ip',
    })
    expect(messages(addressSchema.safeParse({ ...ok, mac: '00:11:22:33:44' }))).toEqual({
      mac: 'ipam:address.errors.mac',
    })
    expect(addressSchema.safeParse({ ...ok, mac: 'AA-BB-CC-DD-EE-FF' }).success).toBe(true)
    expect(messages(addressSchema.safeParse({ ...ok, dns_name: 'bad name' }))).toEqual({
      dns_name: 'ipam:address.errors.dnsName',
    })
    expect(addressSchema.safeParse({ ...ok, dns_name: 'web-01.infra.example.' }).success).toBe(true)
  })

  it('keeps reserved_until only for reservations', () => {
    const reserved = addressSchema.parse({
      ...base,
      status: 'reserved',
      reserved_until: '2027-03-01T10:30',
    })
    expect(toCreateAddressRequest(reserved).reserved_until).toBe(fromLocalInput('2027-03-01T10:30'))
    const assigned = addressSchema.parse({
      ...base,
      asset_id: ASSET,
      is_primary: true,
      mac: 'AA:BB:CC:DD:EE:FF',
      reserved_until: '2027-03-01T10:30',
    })
    const body = toCreateAddressRequest(assigned)
    expect(body).toMatchObject({ reserved_until: null, is_primary: true, mac: 'aa:bb:cc:dd:ee:ff' })
    const manualUpdate = toUpdateAddressRequest(assigned, { source: 'manual' })
    expect('address' in manualUpdate).toBe(false)
    expect('source' in manualUpdate).toBe(false)
    // A discovered row is converted in the same request (the API requires it).
    expect(toUpdateAddressRequest(assigned, { source: 'agent' })).toMatchObject({
      source: 'manual',
    })
  })
})

describe('allocateSchema', () => {
  it('needs an asset only when assigning', () => {
    expect(allocateSchema.safeParse(ALLOCATE_DEFAULTS).success).toBe(false)
    expect(allocateSchema.safeParse({ ...ALLOCATE_DEFAULTS, status: 'reserved' }).success).toBe(
      true,
    )
    expect(allocateSchema.safeParse({ ...ALLOCATE_DEFAULTS, asset_id: ASSET }).success).toBe(true)
  })
})

describe('datetime-local conversion', () => {
  it('round-trips through the local zone', () => {
    const iso = fromLocalInput('2027-01-15T08:05')
    expect(iso).not.toBeNull()
    expect(toLocalInput(iso)).toBe('2027-01-15T08:05')
  })

  it('rejects malformed values', () => {
    expect(fromLocalInput('')).toBeNull()
    expect(fromLocalInput('tomorrow')).toBeNull()
    expect(toLocalInput(null)).toBe('')
    expect(toLocalInput('garbage')).toBe('')
  })
})
