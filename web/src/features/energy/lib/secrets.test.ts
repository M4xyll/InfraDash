import { describe, expect, it } from 'vitest'

import {
  byteLength,
  effectiveMode,
  initialSecret,
  requiredSecretError,
  secretPayload,
  type SecretValue,
} from './secrets'

const keep: SecretValue = { mode: 'keep', value: '' }
const clear: SecretValue = { mode: 'clear', value: '' }
const typed: SecretValue = { mode: 'replace', value: 's3cret' }
const blank: SecretValue = { mode: 'replace', value: '   ' }

describe('initialSecret', () => {
  it('keeps a stored secret and waits for a value otherwise', () => {
    expect(initialSecret(true)).toEqual({ mode: 'keep', value: '' })
    expect(initialSecret(false)).toEqual({ mode: 'replace', value: '' })
  })
})

describe('effectiveMode', () => {
  it('forces replace without a stored value or when it must be typed again', () => {
    expect(effectiveMode(keep, { stored: true })).toBe('keep')
    expect(effectiveMode(keep, { stored: false })).toBe('replace')
    expect(effectiveMode(clear, { stored: true, reenter: true })).toBe('replace')
  })
})

describe('secretPayload', () => {
  it('leaves a kept secret out of the request', () => {
    expect(secretPayload(keep, { stored: true })).toBeUndefined()
  })

  it('clears a stored secret with an empty string', () => {
    expect(secretPayload(clear, { stored: true })).toBe('')
    expect(secretPayload(clear, { stored: false })).toBeUndefined()
  })

  it('sends a typed value verbatim, never a blank one', () => {
    expect(secretPayload({ mode: 'replace', value: ' a b ' }, { stored: false })).toBe(' a b ')
    expect(secretPayload(blank, { stored: true })).toBeUndefined()
  })

  it('sends the typed value again after a retarget, even from "keep"', () => {
    expect(secretPayload({ mode: 'keep', value: 'x' }, { stored: true, reenter: true })).toBe('x')
  })
})

describe('requiredSecretError', () => {
  it('accepts a kept or typed secret', () => {
    expect(requiredSecretError(keep, { stored: true })).toBeNull()
    expect(requiredSecretError(typed, { stored: false })).toBeNull()
  })

  it('explains why a value is needed', () => {
    expect(requiredSecretError(clear, { stored: true })).toBe('energy:secret.cannotClear')
    expect(requiredSecretError(blank, { stored: false })).toBe('common:validation.required')
    expect(requiredSecretError(blank, { stored: true })).toBe('energy:secret.replaceEmpty')
    expect(requiredSecretError(keep, { stored: true, reenter: true })).toBe(
      'energy:secret.reenterRequired',
    )
  })
})

describe('byteLength', () => {
  it('counts UTF-8 bytes', () => {
    expect(byteLength('abc')).toBe(3)
    expect(byteLength('é')).toBe(2)
    expect(byteLength('€')).toBe(3)
  })
})
