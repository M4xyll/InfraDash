import { describe, expect, it } from 'vitest'

import {
  buildConfigPayload,
  buildDefaultValues,
  buildErrorFieldMap,
  buildSchemaFormSchema,
  fieldControl,
  isHttpUrl,
  toInputValue,
} from './fieldSchema'
import type { SchemaContext, SchemaField } from './types'

const f = (overrides: Partial<SchemaField> & Pick<SchemaField, 'key' | 'type'>): SchemaField => ({
  label: overrides.key,
  required: false,
  secret: false,
  ...overrides,
})

/** The Proxmox type as described in docs/api.md §8. */
const proxmox: SchemaField[] = [
  f({ key: 'base_url', type: 'url', required: true }),
  f({ key: 'token_id', type: 'string', required: true }),
  f({ key: 'token_secret', type: 'password', required: true, secret: true }),
  f({ key: 'verify_tls', type: 'boolean', default: true }),
  f({ key: 'tls_fingerprint_sha256', type: 'string' }),
]

const ovh: SchemaField[] = [
  f({
    key: 'endpoint',
    type: 'select',
    required: true,
    default: 'ovh-eu',
    options: [
      { value: 'ovh-eu', label: 'Europe' },
      { value: 'ovh-ca', label: 'Canada' },
    ],
  }),
  f({ key: 'ip_blocks', type: 'string_list' }),
  f({ key: 'max_events', type: 'number' }),
  f({ key: 'headers', type: 'textarea', secret: true }),
]

const create: SchemaContext = { mode: 'create', configuredSecrets: [] }
const edit = (configured: string[] = []): SchemaContext => ({
  mode: 'edit',
  configuredSecrets: configured,
})

function issues(result: {
  success: boolean
  error?: { issues: { path: PropertyKey[]; message: string }[] }
}) {
  return Object.fromEntries((result.error?.issues ?? []).map((i) => [i.path.join('.'), i.message]))
}

describe('fieldControl', () => {
  it('maps field types to controls', () => {
    expect(fieldControl(f({ key: 'a', type: 'url' }))).toBe('url')
    expect(fieldControl(f({ key: 'a', type: 'string_list' }))).toBe('string_list')
    expect(fieldControl(f({ key: 'a', type: 'password' }))).toBe('secret')
    expect(fieldControl(f({ key: 'a', type: 'string', secret: true }))).toBe('secret')
    expect(fieldControl(f({ key: 'a', type: 'textarea', secret: true }))).toBe('secret_textarea')
  })

  it('degrades unknown future types to a text input', () => {
    const future = { ...f({ key: 'a', type: 'string' }), type: 'color' } as unknown as SchemaField
    expect(fieldControl(future)).toBe('text')
  })
})

describe('toInputValue', () => {
  it('coerces stored values to what each control holds', () => {
    expect(toInputValue(f({ key: 'n', type: 'number' }), '42')).toBe(42)
    expect(toInputValue(f({ key: 'n', type: 'number' }), 'x')).toBeNull()
    expect(toInputValue(f({ key: 'b', type: 'boolean' }), 'true')).toBe(true)
    expect(toInputValue(f({ key: 'b', type: 'boolean' }), undefined)).toBe(false)
    expect(toInputValue(f({ key: 'l', type: 'string_list' }), 'a, b\nc')).toEqual(['a', 'b', 'c'])
    expect(toInputValue(f({ key: 's', type: 'string' }), null)).toBe('')
    expect(toInputValue(f({ key: 's', type: 'string' }), { a: 1 })).toBe('{"a":1}')
  })
})

describe('buildDefaultValues', () => {
  it('uses field defaults on create and puts every secret in replace mode', () => {
    expect(buildDefaultValues(proxmox, create)).toEqual({
      config: { base_url: '', token_id: '', verify_tls: true, tls_fingerprint_sha256: '' },
      secrets: { token_secret: { mode: 'replace', value: '' } },
    })
  })

  it('uses the stored config on edit and keeps configured secrets', () => {
    const values = buildDefaultValues(proxmox, edit(['token_secret']), {
      base_url: 'https://pve:8006',
      token_id: 'infradash@pve!sync',
      verify_tls: false,
    })
    expect(values.config).toMatchObject({ base_url: 'https://pve:8006', verify_tls: false })
    // Not stored: falls back to the field default.
    expect(values.config.tls_fingerprint_sha256).toBe('')
    expect(values.secrets.token_secret).toEqual({ mode: 'keep', value: '' })
  })
})

describe('buildSchemaFormSchema', () => {
  it('reports required, URL and secret errors on the right paths', () => {
    const schema = buildSchemaFormSchema(proxmox, create)
    const result = schema.safeParse(buildDefaultValues(proxmox, create))
    expect(result.success).toBe(false)
    expect(issues(result)).toEqual({
      'config.base_url': 'common:validation.required',
      'config.token_id': 'common:validation.required',
      'secrets.token_secret.value': 'common:validation.required',
    })

    const bad = schema.safeParse({
      config: { base_url: 'pve:8006', token_id: 'x', verify_tls: true, tls_fingerprint_sha256: '' },
      secrets: { token_secret: { mode: 'replace', value: 's3cret' } },
    })
    expect(issues(bad)).toEqual({ 'config.base_url': 'common:validation.url' })
  })

  it('accepts a valid configuration', () => {
    const schema = buildSchemaFormSchema(proxmox, create)
    const result = schema.safeParse({
      config: {
        base_url: ' https://pve.example.com:8006 ',
        token_id: 'infradash@pve!sync',
        verify_tls: true,
        tls_fingerprint_sha256: '',
      },
      secrets: { token_secret: { mode: 'replace', value: 'abc' } },
    })
    expect(result.success).toBe(true)
  })

  it('validates selects, numbers and lists', () => {
    const schema = buildSchemaFormSchema(ovh, create)
    const result = schema.safeParse({
      config: { endpoint: 'ovh-mars', ip_blocks: ['203.0.113.0/24'], max_events: Number.NaN },
      secrets: { headers: { mode: 'replace', value: '' } },
    })
    expect(issues(result)).toEqual({
      'config.endpoint': 'common:validation.invalid',
      'config.max_events': 'common:validation.number',
    })
  })

  it('lets a configured secret be kept but not emptied on replace', () => {
    const schema = buildSchemaFormSchema(proxmox, edit(['token_secret']))
    const base = {
      config: {
        base_url: 'https://pve:8006',
        token_id: 'id',
        verify_tls: true,
        tls_fingerprint_sha256: '',
      },
    }
    expect(
      schema.safeParse({ ...base, secrets: { token_secret: { mode: 'keep', value: '' } } }).success,
    ).toBe(true)
    const emptied = schema.safeParse({
      ...base,
      secrets: { token_secret: { mode: 'replace', value: '  ' } },
    })
    expect(issues(emptied)).toEqual({
      'secrets.token_secret.value': 'integrations:secret.replaceEmpty',
    })
    const cleared = schema.safeParse({
      ...base,
      secrets: { token_secret: { mode: 'clear', value: '' } },
    })
    expect(issues(cleared)).toEqual({
      'secrets.token_secret.value': 'integrations:secret.cannotClear',
    })
  })

  it('requires stored secrets again while the URL differs from the stored one', () => {
    const storedConfig = { base_url: 'https://pve:8006', token_id: 'id', verify_tls: true }
    const ctx: SchemaContext = { ...edit(['token_secret']), storedConfig }
    const schema = buildSchemaFormSchema(proxmox, ctx)
    const config = { ...storedConfig, tls_fingerprint_sha256: '' }
    const kept = { token_secret: { mode: 'keep', value: '' } }

    expect(schema.safeParse({ config, secrets: kept }).success).toBe(true)
    const moved = { ...config, base_url: 'https://elsewhere:8006' }
    expect(issues(schema.safeParse({ config: moved, secrets: kept }))).toEqual({
      'secrets.token_secret.value': 'integrations:secret.reenterRequired',
    })
    const typed = { token_secret: { mode: 'keep', value: 'again' } }
    expect(schema.safeParse({ config: moved, secrets: typed }).success).toBe(true)
    // A change elsewhere (token ID) keeps the usual rules.
    expect(
      schema.safeParse({ config: { ...config, token_id: 'other' }, secrets: kept }).success,
    ).toBe(true)
  })

  it('validates URL-typed secrets (notification webhook URLs)', () => {
    const fields = [f({ key: 'webhook_url', type: 'url', secret: true, required: true })]
    const schema = buildSchemaFormSchema(fields, create)
    const result = schema.safeParse({
      config: {},
      secrets: { webhook_url: { mode: 'replace', value: 'discord.com/api/webhooks/1' } },
    })
    expect(issues(result)).toEqual({ 'secrets.webhook_url.value': 'common:validation.url' })
  })
})

describe('buildConfigPayload', () => {
  const values = {
    endpoint: 'ovh-ca',
    ip_blocks: [' 203.0.113.0/24 ', ''],
    max_events: null,
    headers: 'ignored: secret',
  }

  it('omits empty optional values on create and never includes secrets', () => {
    expect(buildConfigPayload(ovh, values, { mode: 'create' })).toEqual({
      endpoint: 'ovh-ca',
      ip_blocks: ['203.0.113.0/24'],
    })
  })

  it('sends cleared values explicitly on edit', () => {
    expect(buildConfigPayload(ovh, { ...values, ip_blocks: [] }, { mode: 'edit' })).toEqual({
      endpoint: 'ovh-ca',
      ip_blocks: [],
      max_events: null,
    })
  })

  it('always sends booleans', () => {
    expect(buildConfigPayload(proxmox, { verify_tls: false }, { mode: 'create' })).toEqual({
      verify_tls: false,
    })
  })
})

describe('buildErrorFieldMap', () => {
  it('maps bare and prefixed API keys to form paths', () => {
    const map = buildErrorFieldMap(proxmox)
    expect(map.base_url).toBe('config.base_url')
    expect(map['config.base_url']).toBe('config.base_url')
    expect(map.token_secret).toBe('secrets.token_secret.value')
    expect(map['secrets.token_secret']).toBe('secrets.token_secret.value')
  })
})

describe('isHttpUrl', () => {
  it('accepts absolute http(s) URLs only', () => {
    expect(isHttpUrl('https://pve.example.com:8006')).toBe(true)
    expect(isHttpUrl('http://10.0.0.1/api')).toBe(true)
    expect(isHttpUrl('ftp://host')).toBe(false)
    expect(isHttpUrl('https://')).toBe(false)
    expect(isHttpUrl('pve.example.com')).toBe(false)
  })
})
