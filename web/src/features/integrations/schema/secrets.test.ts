import { describe, expect, it } from 'vitest'

import {
  buildSecretsPatch,
  effectiveSecret,
  initialSecretValue,
  isSecretField,
  secretError,
} from './secrets'
import type { SchemaContext, SchemaField } from './types'

const secret = (key: string, required = false): SchemaField => ({
  key,
  label: key,
  type: 'password',
  required,
  secret: true,
})

const fields: SchemaField[] = [
  secret('application_secret', true),
  secret('consumer_key'),
  { key: 'endpoint', label: 'Endpoint', type: 'select', required: true, secret: false },
]

const create: SchemaContext = { mode: 'create', configuredSecrets: [] }
const edit: SchemaContext = {
  mode: 'edit',
  configuredSecrets: ['application_secret', 'consumer_key'],
}

describe('isSecretField', () => {
  it('treats password fields as secrets even without the flag', () => {
    expect(isSecretField({ type: 'password', secret: false })).toBe(true)
    expect(isSecretField({ type: 'string', secret: true })).toBe(true)
    expect(isSecretField({ type: 'string', secret: false })).toBe(false)
  })
})

describe('initialSecretValue', () => {
  it('keeps configured secrets and asks for the others', () => {
    expect(initialSecretValue('consumer_key', edit)).toEqual({ mode: 'keep', value: '' })
    expect(initialSecretValue('other', edit)).toEqual({ mode: 'replace', value: '' })
    expect(initialSecretValue('consumer_key', create)).toEqual({ mode: 'replace', value: '' })
  })
})

describe('buildSecretsPatch', () => {
  it('sends every provided secret on create', () => {
    expect(
      buildSecretsPatch(
        fields,
        {
          application_secret: { mode: 'replace', value: 'app' },
          consumer_key: { mode: 'replace', value: '' },
        },
        create,
      ),
    ).toEqual({ application_secret: 'app' })
  })

  it('omits kept secrets on PATCH (the server keeps them)', () => {
    expect(
      buildSecretsPatch(
        fields,
        {
          application_secret: { mode: 'keep', value: '' },
          consumer_key: { mode: 'keep', value: '' },
        },
        edit,
      ),
    ).toBeUndefined()
  })

  it('sends replaced values verbatim and "" for cleared ones', () => {
    expect(
      buildSecretsPatch(
        fields,
        {
          application_secret: { mode: 'replace', value: ' new value ' },
          consumer_key: { mode: 'clear', value: '' },
        },
        edit,
      ),
    ).toEqual({ application_secret: ' new value ', consumer_key: '' })
  })

  it('ignores whitespace-only replacements and clears of unset secrets', () => {
    expect(
      buildSecretsPatch(
        fields,
        {
          application_secret: { mode: 'replace', value: '   ' },
          consumer_key: { mode: 'clear', value: '' },
        },
        { mode: 'edit', configuredSecrets: [] },
      ),
    ).toBeUndefined()
  })

  it('sends every secret to enter again, whatever mode it was left in', () => {
    const left = {
      application_secret: { mode: 'keep', value: 'typed again' },
      consumer_key: { mode: 'clear', value: 'ck' },
    } as const
    expect(buildSecretsPatch(fields, left, edit, ['application_secret', 'consumer_key'])).toEqual({
      application_secret: 'typed again',
      consumer_key: 'ck',
    })
    // Outside re-entry, a kept secret stays out of the PATCH even if text lingers.
    expect(buildSecretsPatch(fields, left, edit)).toEqual({ consumer_key: '' })
  })

  it('never puts non-secret fields in secrets', () => {
    expect(
      buildSecretsPatch(fields, { endpoint: { mode: 'replace', value: 'ovh-eu' } }, create),
    ).toBeUndefined()
  })
})

describe('secretError', () => {
  const required = secret('token', true)
  const optional = secret('signing_secret')
  const configured: SchemaContext = { mode: 'edit', configuredSecrets: ['token', 'signing_secret'] }

  it('requires a value for required secrets that are not stored', () => {
    expect(secretError(required, { mode: 'replace', value: '' }, create)).toBe(
      'common:validation.required',
    )
    expect(secretError(optional, { mode: 'replace', value: '' }, create)).toBeNull()
  })

  it('refuses to clear a required secret', () => {
    expect(secretError(required, { mode: 'clear', value: '' }, configured)).toBe(
      'integrations:secret.cannotClear',
    )
    expect(secretError(optional, { mode: 'clear', value: '' }, configured)).toBeNull()
  })

  it('asks for the new value when replacing a stored secret', () => {
    expect(secretError(optional, { mode: 'replace', value: '' }, configured)).toBe(
      'integrations:secret.replaceEmpty',
    )
    expect(secretError(optional, { mode: 'replace', value: 'x' }, configured)).toBeNull()
    expect(secretError(required, { mode: 'keep', value: '' }, configured)).toBeNull()
  })

  it('requires a secret to enter again, so it can be neither kept nor removed', () => {
    for (const mode of ['keep', 'replace', 'clear'] as const) {
      expect(secretError(optional, { mode, value: ' ' }, configured, true)).toBe(
        'integrations:secret.reenterRequired',
      )
      expect(secretError(optional, { mode, value: 'again' }, configured, true)).toBeNull()
    }
  })
})

describe('effectiveSecret', () => {
  it('turns a secret to enter again into a replacement', () => {
    expect(effectiveSecret({ mode: 'keep', value: 'x' }, true)).toEqual({
      mode: 'replace',
      value: 'x',
    })
    expect(effectiveSecret({ mode: 'keep', value: '' }, false)).toEqual({ mode: 'keep', value: '' })
  })
})
