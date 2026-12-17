import { describe, expect, it } from 'vitest'

import type { EnergyPDU } from '@/api/types'

import {
  buildPduSchema,
  oidTemplateError,
  pduDefaults,
  pduIssues,
  pduRetarget,
  pduSecretContext,
  toPduRequest,
  type PduFormValues,
} from './pduForm'

function pdu(overrides: Partial<EnergyPDU>): EnergyPDU {
  return {
    id: 'p1',
    name: 'rack-a',
    location: { id: 'loc', name: 'Paris' },
    host: 'pdu-a.example',
    port: 161,
    snmp_version: 'v2c',
    v3_username: '',
    v3_auth_protocol: '',
    v3_priv_protocol: '',
    profile: 'apc',
    oid_template: '',
    multiplier: 1,
    secret_fields_set: ['community'],
    outlets: [],
    notes: '',
    created_at: '2026-12-01T00:00:00Z',
    updated_at: '2026-12-01T00:00:00Z',
    ...overrides,
  }
}

const v2c = pdu({})
const v3 = pdu({
  snmp_version: 'v3',
  v3_username: 'monitor',
  v3_auth_protocol: 'sha256',
  v3_priv_protocol: 'aes',
  secret_fields_set: ['auth_password', 'priv_password'],
})

function values(base: EnergyPDU | null, patch: (v: PduFormValues) => void = () => {}) {
  const v = pduDefaults(base)
  patch(v)
  return v
}

const paths = (issues: { path: (string | number)[]; message: string }[]) =>
  Object.fromEntries(issues.map((i) => [i.path.join('.'), i.message]))

describe('pduDefaults', () => {
  it('starts a new PDU as SNMP v2c on port 161', () => {
    const v = pduDefaults(null)
    expect(v).toMatchObject({ snmp_version: 'v2c', port: 161, profile: 'apc', multiplier: 1 })
    expect(v.secrets.community.mode).toBe('replace')
  })

  it('maps empty protocols to "none" and keeps stored secrets', () => {
    const v = pduDefaults(v2c)
    expect(v).toMatchObject({
      v3_auth_protocol: 'none',
      v3_priv_protocol: 'none',
      location_id: 'loc',
    })
    expect(v.secrets.community.mode).toBe('keep')
    expect(pduDefaults(v3).secrets.auth_password.mode).toBe('keep')
  })
})

describe('retarget', () => {
  it('requires the secrets again when host or port change', () => {
    expect(
      pduRetarget(
        v2c,
        values(v2c, (v) => (v.host = 'PDU-A.example.')),
      ),
    ).toBe(false)
    expect(
      pduRetarget(
        v2c,
        values(v2c, (v) => (v.port = 1161)),
      ),
    ).toBe(true)
    expect(
      pduSecretContext(
        v2c,
        values(v2c, (v) => (v.host = 'x.example')),
        'community',
      ),
    ).toEqual({
      stored: true,
      reenter: true,
    })
  })

  it('starts from no secrets after a version switch', () => {
    const switched = values(v2c, (v) => {
      v.snmp_version = 'v3'
      v.host = 'other.example'
    })
    expect(pduRetarget(v2c, switched)).toBe(false)
    expect(pduSecretContext(v2c, switched, 'auth_password')).toEqual({
      stored: false,
      reenter: false,
    })
  })
})

describe('oidTemplateError', () => {
  it('accepts a numeric OID with one placeholder', () => {
    expect(oidTemplateError('1.3.6.1.4.1.318.1.1.26.9.4.3.1.7.{outlet}')).toBeNull()
    expect(oidTemplateError('.1.3.6.{outlet}.1')).toBeNull()
  })

  it('refuses malformed templates', () => {
    expect(oidTemplateError(' ')).toBe('common:validation.required')
    expect(oidTemplateError('1.3.6.1')).toBe('energy:validation.oidPlaceholder')
    expect(oidTemplateError('1.3.{outlet}.{outlet}')).toBe('energy:validation.oidPlaceholder')
    expect(oidTemplateError('1.{outlet}')).toBe('energy:validation.oid')
    expect(oidTemplateError('1.3.six.{outlet}')).toBe('energy:validation.oid')
    expect(oidTemplateError('1.3.4294967296.{outlet}')).toBe('energy:validation.oid')
    expect(oidTemplateError(`1.3.${'1.'.repeat(130)}{outlet}`)).toBe('common:validation.tooLong')
  })
})

describe('pduIssues', () => {
  it('validates a new v2c PDU', () => {
    const v = values(null, (v) => {
      v.port = 0
      v.multiplier = 0
      v.profile = 'custom'
    })
    expect(paths(pduIssues(v, null))).toEqual({
      name: 'common:validation.required',
      host: 'common:validation.required',
      port: 'common:validation.invalid',
      'secrets.community.value': 'common:validation.required',
      oid_template: 'common:validation.required',
      multiplier: 'common:validation.tooSmall',
    })
  })

  it('checks the v3 user, protocols and password lengths', () => {
    const v = values(null, (v) => {
      v.name = 'rack-b'
      v.host = '10.0.0.9'
      v.snmp_version = 'v3'
      v.v3_priv_protocol = 'aes'
      v.secrets.priv_password = { mode: 'replace', value: 'short' }
    })
    expect(paths(pduIssues(v, null))).toEqual({
      v3_username: 'common:validation.required',
      v3_priv_protocol: 'energy:validation.privNeedsAuth',
      'secrets.priv_password.value': 'energy:validation.snmpPasswordShort',
    })
  })

  it('accepts an unchanged PDU with its stored secrets', () => {
    expect(pduIssues(pduDefaults(v2c), v2c)).toEqual([])
    expect(pduIssues(pduDefaults(v3), v3)).toEqual([])
    expect(buildPduSchema(v3).safeParse(pduDefaults(v3)).success).toBe(true)
  })
})

describe('toPduRequest', () => {
  it('sends a new v2c PDU with its community', () => {
    const v = values(null, (v) => {
      v.name = ' rack-b '
      v.host = ' pdu-b.example '
      v.v3_username = 'ignored'
      v.oid_template = 'ignored'
      v.secrets.community = { mode: 'replace', value: 'public' }
    })
    expect(toPduRequest(v, null)).toEqual({
      name: 'rack-b',
      location_id: null,
      host: 'pdu-b.example',
      port: 161,
      snmp_version: 'v2c',
      v3_username: '',
      v3_auth_protocol: '',
      v3_priv_protocol: '',
      profile: 'apc',
      oid_template: '',
      multiplier: 1,
      notes: '',
      secrets: { community: 'public' },
    })
  })

  it('omits kept secrets and sends the custom OID', () => {
    const v = values(v2c, (v) => {
      v.profile = 'custom'
      v.oid_template = ' 1.3.6.1.{outlet} '
      v.location_id = null
    })
    const body = toPduRequest(v, v2c)
    expect(body.secrets).toBeUndefined()
    expect(body.oid_template).toBe('1.3.6.1.{outlet}')
    expect(body.location_id).toBeNull()
  })

  it('clears a stored v3 password whose protocol is switched off', () => {
    const v = values(v3, (v) => (v.v3_priv_protocol = 'none'))
    const body = toPduRequest(v, v3)
    expect(body.v3_priv_protocol).toBe('')
    expect(body.secrets).toEqual({ priv_password: '' })
  })

  it('resends every secret in use after a retarget', () => {
    const v = values(v3, (v) => {
      v.host = 'pdu-c.example'
      v.secrets.auth_password = { mode: 'keep', value: 'auth-pass' }
      v.secrets.priv_password = { mode: 'keep', value: 'priv-pass' }
    })
    expect(pduIssues(v, v3)).toEqual([])
    expect(toPduRequest(v, v3).secrets).toEqual({
      auth_password: 'auth-pass',
      priv_password: 'priv-pass',
    })
  })

  it('sends the new secrets after a version switch', () => {
    const v = values(v3, (v) => {
      v.snmp_version = 'v2c'
      v.secrets.community = { mode: 'replace', value: 'private' }
    })
    const body = toPduRequest(v, v3)
    expect(body).toMatchObject({ snmp_version: 'v2c', v3_username: '', v3_auth_protocol: '' })
    expect(body.secrets).toEqual({ community: 'private' })
  })
})
