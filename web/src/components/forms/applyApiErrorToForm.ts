import type { FieldValues, Path, UseFormReturn } from 'react-hook-form'

import { isApiError } from '@/api/errors'

export interface ApplyApiErrorOptions {
  /** Maps API detail keys to form field names when they differ (e.g. { routed_to_asset_id: 'routed_to' }). */
  fieldMap?: Record<string, string>
}

/**
 * Maps a 422 ApiError's `details` ({ field: message }) onto the form's fields.
 * Keys that match no registered field are reported as the root error.
 * Returns true when at least one field error was set.
 */
export function applyApiErrorToForm<T extends FieldValues>(
  error: unknown,
  form: Pick<UseFormReturn<T>, 'setError' | 'getValues'>,
  options: ApplyApiErrorOptions = {},
): boolean {
  if (!isApiError(error) || !error.isValidationError) return false
  const entries = Object.entries(error.details)
  if (entries.length === 0) return false

  const values = form.getValues() as Record<string, unknown>
  const unmatched: string[] = []
  let applied = 0
  let first = true
  for (const [key, message] of entries) {
    const field = options.fieldMap?.[key] ?? key
    if (hasPath(values, field)) {
      form.setError(field as Path<T>, { type: 'server', message }, { shouldFocus: first })
      first = false
      applied++
    } else {
      unmatched.push(`${key}: ${message}`)
    }
  }
  if (unmatched.length > 0) {
    form.setError('root.server', { type: 'server', message: unmatched.join('\n') })
  }
  return applied > 0
}

/** True when `path` (dotted, e.g. "config.chat_id") exists in the form values. */
function hasPath(values: Record<string, unknown>, path: string): boolean {
  let current: unknown = values
  for (const part of path.split('.')) {
    if (current === null || typeof current !== 'object' || !(part in current)) return false
    current = (current as Record<string, unknown>)[part]
  }
  return true
}
