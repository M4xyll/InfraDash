import { describe, expect, it, vi } from 'vitest'

import { ApiError } from '@/api/errors'

import { applyAuthErrorToForm, authDetailMessage, classifyTwoFactorError } from './authErrors'

const invalid = (details: Record<string, string>) =>
  new ApiError(422, 'validation_failed', 'Validation failed', details)

describe('classifyTwoFactorError', () => {
  it('recognises wrong codes and passwords', () => {
    expect(classifyTwoFactorError(invalid({ code: 'Invalid verification code' }))).toBe(
      'invalidCode',
    )
    expect(classifyTwoFactorError(invalid({ password: 'is incorrect' }))).toBe('wrongPassword')
  })

  it('recognises the 409 conflicts', () => {
    expect(
      classifyTwoFactorError(new ApiError(409, 'conflict', 'Start the two-factor setup first')),
    ).toBe('setupExpired')
    expect(
      classifyTwoFactorError(
        new ApiError(409, 'conflict', 'Two-factor authentication is already enabled'),
      ),
    ).toBe('alreadyEnabled')
  })

  it('ignores other errors', () => {
    expect(classifyTwoFactorError(new ApiError(429, 'rate_limited', 'Slow down'))).toBeNull()
    expect(classifyTwoFactorError(invalid({ other: 'x' }))).toBeNull()
    expect(classifyTwoFactorError(new Error('boom'))).toBeNull()
  })
})

describe('authDetailMessage', () => {
  it('localises the known server messages', () => {
    expect(authDetailMessage('code', 'Invalid verification code')).toBe(
      'profile:errors.invalidCode',
    )
    expect(authDetailMessage('password', 'is incorrect')).toBe('profile:errors.wrongPassword')
    expect(authDetailMessage('password', 'is required')).toBe('common:validation.required')
  })

  it('keeps unknown messages', () => {
    expect(authDetailMessage('password', 'must be at least 12 characters')).toBe(
      'must be at least 12 characters',
    )
  })
})

describe('applyAuthErrorToForm', () => {
  it('sets localised messages on matching fields', () => {
    const setError = vi.fn()
    const form = { setError, getValues: () => ({ password: '', code: '' }) }
    const applied = applyAuthErrorToForm(
      invalid({ code: 'Invalid verification code', unknown: 'x' }),
      form,
    )
    expect(applied).toBe(true)
    expect(setError).toHaveBeenCalledOnce()
    expect(setError).toHaveBeenCalledWith(
      'code',
      { type: 'server', message: 'profile:errors.invalidCode' },
      { shouldFocus: true },
    )
  })

  it('returns false when nothing matched', () => {
    const form = { setError: vi.fn(), getValues: () => ({ password: '' }) }
    expect(applyAuthErrorToForm(invalid({ other: 'x' }), form)).toBe(false)
    expect(applyAuthErrorToForm(new ApiError(500, 'internal', 'x'), form)).toBe(false)
  })
})
