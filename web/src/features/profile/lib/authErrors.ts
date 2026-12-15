import type { FieldValues, Path, UseFormSetError } from 'react-hook-form'

import { isApiError } from '@/api/errors'

/**
 * Failures of the 2FA endpoints the profile explains in the user's language
 * (the server answers in English): wrong code or password (422 details),
 * expired enrolment and an already-enabled factor (409).
 */
export type TwoFactorIssue = 'invalidCode' | 'wrongPassword' | 'setupExpired' | 'alreadyEnabled'

/** Recognises a 2FA failure; null for anything else (network, rate limit...). */
export function classifyTwoFactorError(error: unknown): TwoFactorIssue | null {
  if (!isApiError(error)) return null
  if (error.isValidationError) {
    if (error.details.code) return 'invalidCode'
    if (error.details.password) return 'wrongPassword'
    return null
  }
  if (error.status === 409) {
    const message = error.message.toLowerCase()
    if (message.includes('setup first')) return 'setupExpired'
    if (message.includes('already enabled')) return 'alreadyEnabled'
  }
  return null
}

/** i18n key of a 422 detail of the auth endpoints, or the server text when unknown. */
export function authDetailMessage(field: string, message: string): string {
  const lower = message.toLowerCase()
  if (field === 'code' && lower.includes('invalid')) return 'profile:errors.invalidCode'
  if (lower === 'is incorrect') return 'profile:errors.wrongPassword'
  if (lower === 'is required') return 'common:validation.required'
  return message
}

/** The parts of a react-hook-form instance the mapping needs. */
export interface AuthErrorTarget<T extends FieldValues> {
  setError: UseFormSetError<T>
  getValues: () => T
}

/**
 * Puts the 422 details of an auth endpoint on the form's fields, localised.
 * Returns false when nothing matched (the caller rethrows to <Form>).
 */
export function applyAuthErrorToForm<T extends FieldValues>(
  error: unknown,
  form: AuthErrorTarget<T>,
): boolean {
  if (!isApiError(error) || !error.isValidationError) return false
  const values: Record<string, unknown> = form.getValues()
  let first = true
  for (const [field, message] of Object.entries(error.details)) {
    if (!(field in values)) continue
    form.setError(
      field as Path<T>,
      { type: 'server', message: authDetailMessage(field, message) },
      { shouldFocus: first },
    )
    first = false
  }
  return !first
}
