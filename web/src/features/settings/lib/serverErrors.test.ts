import { describe, expect, it, vi } from 'vitest'

import { ApiError } from '@/api/errors'

import { applySettingsErrorToForm, settingsDetailMessage } from './serverErrors'

describe('settingsDetailMessage', () => {
  it.each([
    ['must be between 6 and 720', 'settings:validation.outOfRange'],
    ['must be at most 64 characters', 'common:validation.tooLong'],
    ['must be an integer', 'common:validation.integer'],
    ['is required', 'common:validation.required'],
    ['must be an absolute http(s) URL', 'settings:validation.publicUrl'],
  ])('localises "%s"', (message, key) => {
    expect(settingsDetailMessage(message)).toBe(key)
  })

  it('keeps unknown messages', () => {
    expect(settingsDetailMessage('unsupported setting')).toBe('unsupported setting')
  })
})

describe('applySettingsErrorToForm', () => {
  const values = { instance: { name: 'x', public_url: '' }, audit: { retention_days: 1 } }
  const invalid = (details: Record<string, string>) =>
    new ApiError(422, 'validation_failed', 'Validation failed', details)

  it('maps dotted wire keys onto nested fields', () => {
    const setError = vi.fn()
    const applied = applySettingsErrorToForm(
      invalid({ 'audit.retention_days': 'must be between 30 and 3650' }),
      { setError, getValues: () => values },
    )
    expect(applied).toBe(true)
    expect(setError).toHaveBeenCalledWith(
      'audit.retention_days',
      { type: 'server', message: 'settings:validation.outOfRange' },
      { shouldFocus: true },
    )
  })

  it('leaves unknown keys to the generic handler', () => {
    const setError = vi.fn()
    const form = { setError, getValues: () => values }
    expect(applySettingsErrorToForm(invalid({ 'nope.key': 'unsupported setting' }), form)).toBe(
      false,
    )
    expect(applySettingsErrorToForm(new ApiError(500, 'internal', 'x'), form)).toBe(false)
    expect(setError).not.toHaveBeenCalled()
  })
})
