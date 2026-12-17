import { describe, expect, it } from 'vitest'

import type { EnergySource } from '@/api/types'

import {
  buildSourceSchema,
  sourceDefaults,
  sourceIssues,
  sourceRetarget,
  toSourceRequest,
  type SourceFormValues,
} from './sourceForm'

const ASSET = { id: 'a1', kind: 'server', name: 'web-01', status: 'up' } as const
const PDU = { id: 'p1', name: 'rack-a' }

function source(overrides: Partial<EnergySource>): EnergySource {
  return {
    asset: ASSET,
    type: 'redfish',
    enabled: true,
    poll_interval_seconds: 60,
    config: {
      url: 'https://bmc.example',
      username: 'monitor',
      verify_tls: true,
      tls_fingerprint_sha256: '',
      chassis_id: '',
    },
    secret_fields_set: ['password'],
    outlets: [],
    status: 'ok',
    last_error: '',
    last_reading_at: null,
    last_watts: null,
    created_at: '2026-12-01T00:00:00Z',
    updated_at: '2026-12-01T00:00:00Z',
    ...overrides,
  }
}

const redfish = source({})
const ipmi = source({
  type: 'ipmi',
  config: { host: '10.0.0.5', port: 623, username: 'admin', cipher_suite: 17, privilege: 'user' },
})

function values(base: EnergySource | null, patch: (v: SourceFormValues) => void): SourceFormValues {
  const v = sourceDefaults(base)
  patch(v)
  return v
}

const paths = (issues: { path: (string | number)[]; message: string }[]) =>
  Object.fromEntries(issues.map((i) => [i.path.join('.'), i.message]))

describe('sourceDefaults', () => {
  it('starts a new source as Redfish polled every minute, password to type', () => {
    const v = sourceDefaults(null)
    expect(v).toMatchObject({ type: 'redfish', enabled: true, poll_interval_seconds: 60 })
    expect(v.secrets.password).toEqual({ mode: 'replace', value: '' })
    expect(v.config.port).toBe(623)
    expect(v.outlets).toEqual([{ pdu_id: '', outlet: null }])
  })

  it('loads an existing source and keeps its stored password', () => {
    const v = sourceDefaults(ipmi)
    expect(v.config).toMatchObject({ host: '10.0.0.5', username: 'admin', cipher_suite: '17' })
    expect(v.secrets.password.mode).toBe('keep')
    const pdu = sourceDefaults(
      source({
        type: 'pdu',
        config: {},
        secret_fields_set: [],
        outlets: [{ pdu: PDU, outlet: 4 }],
      }),
    )
    expect(pdu.outlets).toEqual([{ pdu_id: 'p1', outlet: 4 }])
  })
})

describe('sourceRetarget', () => {
  it('detects a new BMC URL, ignoring the trailing slash', () => {
    expect(
      sourceRetarget(
        redfish,
        values(redfish, (v) => (v.config.url = 'https://bmc.example/')),
      ),
    ).toBeNull()
    expect(
      sourceRetarget(
        redfish,
        values(redfish, (v) => (v.config.url = 'https://evil.example')),
      ),
    ).toBe('url')
  })

  it('detects a new IPMI host or port', () => {
    expect(
      sourceRetarget(
        ipmi,
        values(ipmi, (v) => (v.config.host = ' 10.0.0.5 ')),
      ),
    ).toBeNull()
    expect(
      sourceRetarget(
        ipmi,
        values(ipmi, (v) => (v.config.port = 624)),
      ),
    ).toBe('host')
  })

  it('does not apply without a stored password of that type', () => {
    expect(sourceRetarget(null, sourceDefaults(null))).toBeNull()
    expect(
      sourceRetarget(
        redfish,
        values(redfish, (v) => (v.type = 'ipmi')),
      ),
    ).toBeNull()
  })
})

describe('sourceIssues', () => {
  it('validates only the selected type', () => {
    const v = values(null, (v) => {
      v.type = 'manual'
      v.config.watts = 250
      v.config.url = 'not a url'
    })
    expect(sourceIssues(v, null)).toEqual([])
  })

  it('checks a Redfish source', () => {
    const v = values(null, (v) => {
      v.config.url = 'http://bmc.example'
      v.config.username = ''
      v.config.verify_tls = false
      v.config.chassis_id = 'bad id'
      v.poll_interval_seconds = 5
    })
    expect(paths(sourceIssues(v, null))).toEqual({
      'config.url': 'energy:validation.httpsUrl',
      'config.username': 'common:validation.required',
      'config.tls_fingerprint_sha256': 'energy:validation.fingerprintRequired',
      'config.chassis_id': 'energy:validation.chassisId',
      'secrets.password.value': 'common:validation.required',
      poll_interval_seconds: 'common:validation.tooSmall',
    })
  })

  it('keeps the stored password unless the URL changes', () => {
    expect(sourceIssues(sourceDefaults(redfish), redfish)).toEqual([])
    const moved = values(redfish, (v) => (v.config.url = 'https://other.example'))
    expect(paths(sourceIssues(moved, redfish))).toEqual({
      'secrets.password.value': 'energy:secret.reenterRequired',
    })
  })

  it('counts IPMI limits in bytes', () => {
    const v = values(null, (v) => {
      v.type = 'ipmi'
      v.config.host = 'bmc_01'
      v.config.port = 70_000
      v.config.username = 'é'.repeat(9)
      v.secrets.password = { mode: 'replace', value: 'é'.repeat(11) }
    })
    expect(paths(sourceIssues(v, null))).toEqual({
      'config.host': 'energy:validation.host',
      'config.port': 'common:validation.tooLarge',
      'config.username': 'energy:validation.ipmiUsername',
      'secrets.password.value': 'energy:validation.ipmiPassword',
    })
  })

  it('requires a password again when the type changes', () => {
    const v = values(redfish, (v) => {
      v.type = 'ipmi'
      v.config.host = 'bmc.example'
    })
    expect(paths(sourceIssues(v, redfish))['secrets.password.value']).toBe(
      'common:validation.required',
    )
  })

  it('checks the outlets of a PDU source', () => {
    const v = values(null, (v) => {
      v.type = 'pdu'
      v.outlets = [
        { pdu_id: 'p1', outlet: 3 },
        { pdu_id: 'p1', outlet: 3 },
        { pdu_id: '', outlet: 0 },
        { pdu_id: 'p1', outlet: 2.5 },
      ]
    })
    expect(paths(sourceIssues(v, null))).toEqual({
      'outlets.1.outlet': 'energy:validation.outletTwice',
      'outlets.2.pdu_id': 'common:validation.required',
      'outlets.2.outlet': 'common:validation.tooSmall',
      'outlets.3.outlet': 'common:validation.integer',
    })
    const none = values(null, (v) => {
      v.type = 'pdu'
      v.outlets = []
    })
    expect(paths(sourceIssues(none, null))).toEqual({ outlets: 'energy:validation.outletCount' })
  })

  it('bounds a fixed wattage', () => {
    const v = values(null, (v) => {
      v.type = 'manual'
      v.config.watts = 0
    })
    expect(paths(sourceIssues(v, null))).toEqual({ 'config.watts': 'common:validation.tooSmall' })
    v.config.watts = 100_001
    expect(paths(sourceIssues(v, null))).toEqual({ 'config.watts': 'common:validation.tooLarge' })
  })

  it('feeds the zod schema', () => {
    const schema = buildSourceSchema(null)
    const result = schema.safeParse(values(null, (v) => (v.config.url = '')))
    expect(result.success).toBe(false)
    expect(result.error?.issues.map((i) => i.path.join('.'))).toContain('config.url')
  })
})

describe('toSourceRequest', () => {
  it('sends the full Redfish config and the typed password', () => {
    const v = values(null, (v) => {
      v.config.url = ' https://bmc.example/ '
      v.config.username = ' monitor '
      v.config.tls_fingerprint_sha256 = ' AA '
      v.secrets.password = { mode: 'replace', value: ' pass word ' }
    })
    expect(toSourceRequest(v, null)).toEqual({
      type: 'redfish',
      enabled: true,
      poll_interval_seconds: 60,
      config: {
        url: 'https://bmc.example',
        username: 'monitor',
        verify_tls: true,
        tls_fingerprint_sha256: 'AA',
        chassis_id: '',
      },
      secrets: { password: ' pass word ' },
    })
  })

  it('omits a kept password', () => {
    expect(toSourceRequest(sourceDefaults(ipmi), ipmi)).toEqual({
      type: 'ipmi',
      enabled: true,
      poll_interval_seconds: 60,
      config: {
        host: '10.0.0.5',
        port: 623,
        username: 'admin',
        cipher_suite: 17,
        privilege: 'user',
      },
    })
  })

  it('resends the password typed after a retarget', () => {
    const v = values(ipmi, (v) => {
      v.config.host = '10.0.0.6'
      v.secrets.password = { mode: 'keep', value: 'again' }
    })
    expect(toSourceRequest(v, ipmi).secrets).toEqual({ password: 'again' })
  })

  it('sends only outlets for a PDU source and only watts for a fixed one', () => {
    const pdu = values(redfish, (v) => {
      v.type = 'pdu'
      v.outlets = [{ pdu_id: 'p1', outlet: 7 }]
      v.enabled = false
      v.poll_interval_seconds = 300
    })
    expect(toSourceRequest(pdu, redfish)).toEqual({
      type: 'pdu',
      enabled: false,
      poll_interval_seconds: 300,
      outlets: [{ pdu_id: 'p1', outlet: 7 }],
    })
    const manual = values(null, (v) => {
      v.type = 'manual'
      v.config.watts = 180
    })
    expect(toSourceRequest(manual, null)).toEqual({
      type: 'manual',
      enabled: true,
      poll_interval_seconds: 60,
      config: { watts: 180 },
    })
  })
})
