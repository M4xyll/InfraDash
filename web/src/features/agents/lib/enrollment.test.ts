import { describe, expect, it } from 'vitest'

import type { Agent, EnrollmentToken } from '@/api/types'

import {
  agentConnection,
  connectionParams,
  parseConnection,
  remainingUses,
  sortCapabilities,
  sortTokens,
} from './agentState'
import {
  buildEnrollmentRequest,
  enrolledCount,
  findEnrolledAgent,
  serverUrlOf,
  toEnrolledAgent,
} from './enrollment'
import {
  INTERVAL_STOPS,
  intervalToStop,
  isValidInterval,
  reportsPerDay,
  stopToInterval,
} from './interval'
import { initialWizardState } from './wizard'

const draft = initialWizardState().draft

const token = (overrides: Partial<EnrollmentToken> = {}): EnrollmentToken => ({
  id: 't1',
  name: '',
  token_prefix: 'ide_abcd',
  asset: null,
  asset_kind: 'server',
  parent_asset: null,
  location: null,
  max_uses: 1,
  use_count: 0,
  expires_at: '2026-12-16T10:00:00Z',
  revoked_at: null,
  created_at: '2026-12-15T10:00:00Z',
  state: 'active',
  ...overrides,
})

const agent = (id: string, createdAt: string, overrides: Partial<Agent> = {}): Agent => ({
  id,
  asset: { id: `asset-${id}`, kind: 'server', name: `host-${id}`, status: 'up' },
  status: 'active',
  online: true,
  version: '1.0.0',
  protocol_version: 1,
  os: 'linux',
  arch: 'amd64',
  hostname: `host-${id}`,
  capabilities: [],
  report_interval_seconds: 10,
  collect_docker: true,
  collect_proxmox: true,
  last_seen_at: createdAt,
  last_ip: '10.0.0.1',
  last_inventory_at: null,
  created_at: createdAt,
  updated_at: createdAt,
  ...overrides,
})

describe('buildEnrollmentRequest', () => {
  it('creates a server token with location and optional name', () => {
    expect(buildEnrollmentRequest({ ...draft, locationId: 'loc', name: ' web ' })).toEqual({
      asset_kind: 'server',
      location_id: 'loc',
      name: 'web',
      max_uses: 1,
      expires_in_hours: 24,
    })
  })

  it('binds a VM to its host', () => {
    expect(
      buildEnrollmentRequest({
        ...draft,
        mode: 'new_vm',
        parent: { id: 'h1', name: 'pve', kind: 'server' },
        maxUses: 20,
        expiresInHours: 72,
      }),
    ).toEqual({ asset_kind: 'vm', parent_asset_id: 'h1', max_uses: 20, expires_in_hours: 72 })
  })

  it('binds an existing asset and ignores the location', () => {
    expect(
      buildEnrollmentRequest({
        ...draft,
        mode: 'existing',
        asset: { id: 'v9', name: 'db', kind: 'vm' },
        // A bound token enrols exactly one machine, whatever was picked before.
        maxUses: 20,
        locationId: 'ignored',
        parent: { id: 'ignored', name: 'x', kind: 'server' },
      }),
    ).toEqual({ asset_id: 'v9', asset_kind: 'vm', max_uses: 1, expires_in_hours: 24 })
  })
})

describe('enrolment detection', () => {
  it('counts uses since creation', () => {
    const created = token({ use_count: 0 })
    expect(enrolledCount(undefined, created)).toBe(0)
    expect(enrolledCount(token({ use_count: 2 }), created)).toBe(2)
  })

  it('prefers the agent on the bound asset', () => {
    const bound = agent('b', '2026-12-01T00:00:00Z', {
      asset: { id: 'srv', kind: 'server', name: 'srv', status: 'up' },
    })
    const found = findEnrolledAgent(
      [agent('x', '2026-12-15T10:05:00Z'), bound],
      token({ asset: bound.asset }),
      null,
    )
    expect(found?.id).toBe('b')
  })

  it('uses the realtime hint, else the newest agent created after the token', () => {
    const agents = [
      agent('old', '2026-12-10T00:00:00Z'),
      agent('a', '2026-12-15T10:01:00Z'),
      agent('b', '2026-12-15T10:02:00Z'),
    ]
    expect(findEnrolledAgent(agents, token(), { agentId: 'a', assetId: null })?.id).toBe('a')
    expect(findEnrolledAgent(agents, token(), null)?.id).toBe('b')
    expect(findEnrolledAgent([agents[0]!], token(), null)).toBeNull()
  })

  it('tolerates small clock skew and skips revoked agents', () => {
    const skewed = agent('s', '2026-12-15T09:59:00Z')
    const revoked = agent('r', '2026-12-15T10:03:00Z', { status: 'revoked' })
    expect(findEnrolledAgent([skewed, revoked], token(), null)?.id).toBe('s')
  })

  it('summarises the enrolled agent', () => {
    expect(toEnrolledAgent(agent('a', '2026-12-15T10:01:00Z'), 1)).toEqual({
      agentId: 'a',
      assetId: 'asset-a',
      assetName: 'host-a',
      hostname: 'host-a',
      count: 1,
    })
    expect(toEnrolledAgent(null, 2).assetId).toBeNull()
  })
})

describe('serverUrlOf', () => {
  it('reads the server URL embedded in the install command', () => {
    expect(
      serverUrlOf(
        '(echo INFRADASH_ENROLL_TOKEN=ide_x; curl -fsSL https://dash.example.com:8443/install.sh) | sudo bash -s',
      ),
    ).toBe('https://dash.example.com:8443')
    expect(
      serverUrlOf(
        '(echo INFRADASH_ENROLL_TOKEN=ide_x; curl -fsSL http://10.0.0.5/infradash/install.sh) | sudo bash -s -- --premium',
      ),
    ).toBe('http://10.0.0.5/infradash')
    expect(serverUrlOf('echo nothing')).toBeNull()
  })

  it('still reads the older --token form', () => {
    expect(
      serverUrlOf(
        'curl -fsSL https://dash.example.com:8443/install.sh | sudo bash -s -- --token ide_x',
      ),
    ).toBe('https://dash.example.com:8443')
  })
})

describe('report interval scale', () => {
  it('snaps to the closest stop', () => {
    expect(stopToInterval(intervalToStop(10))).toBe(10)
    expect(stopToInterval(intervalToStop(25))).toBe(20)
    expect(stopToInterval(intervalToStop(4000))).toBe(3600)
    expect(stopToInterval(-3)).toBe(5)
    expect(stopToInterval(99)).toBe(3600)
    expect(INTERVAL_STOPS[0]).toBe(5)
  })

  it('validates and estimates volume', () => {
    expect(isValidInterval(5)).toBe(true)
    expect(isValidInterval(3601)).toBe(false)
    expect(isValidInterval(7.5)).toBe(false)
    expect(isValidInterval(null)).toBe(false)
    expect(reportsPerDay(10)).toBe(8640)
  })
})

describe('agent state helpers', () => {
  it('derives the connection state', () => {
    expect(agentConnection({ status: 'active', online: true })).toBe('online')
    expect(agentConnection({ status: 'active', online: false })).toBe('offline')
    expect(agentConnection({ status: 'revoked', online: true })).toBe('revoked')
  })

  it('maps the URL filter to API params', () => {
    expect(parseConnection('offline')).toBe('offline')
    expect(parseConnection('bogus')).toBeNull()
    expect(connectionParams('online')).toEqual({ status: 'active', online: true })
    expect(connectionParams('revoked')).toEqual({ status: 'revoked' })
    expect(connectionParams(null)).toEqual({})
  })

  it('orders capabilities and tokens', () => {
    expect(sortCapabilities(['zfs', 'lxc', 'docker'])).toEqual(['docker', 'zfs', 'lxc'])
    expect(remainingUses({ max_uses: 10, use_count: 3 })).toBe(7)
    const sorted = sortTokens([
      token({ id: 'old', state: 'expired', created_at: '2026-12-14T00:00:00Z' }),
      token({ id: 'new', state: 'active', created_at: '2026-12-13T00:00:00Z' }),
      token({ id: 'newest', state: 'revoked', created_at: '2026-12-15T00:00:00Z' }),
    ])
    expect(sorted.map((t) => t.id)).toEqual(['new', 'newest', 'old'])
  })
})
