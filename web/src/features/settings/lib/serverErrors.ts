import type { FieldValues, Path, UseFormSetError } from 'react-hook-form'

import { isApiError } from '@/api/errors'

/**
 * Known messages of the server's settings validation
 * (internal/server/settings/store.go), as i18n keys: the server answers in
 * English, the form speaks the user's language. Unknown messages are kept.
 */
const MESSAGES: [RegExp, string][] = [
  [/^must be between -?\d+ and -?\d+$/i, 'settings:validation.outOfRange'],
  [/^must be at most \d+ characters$/i, 'common:validation.tooLong'],
  [/^must be an integer$/i, 'common:validation.integer'],
  [/^is required$/i, 'common:validation.required'],
  [/^must be an absolute http\(s\) URL$/i, 'settings:validation.publicUrl'],
]

/** i18n key of a settings 422 detail, or the server text when unknown. */
export function settingsDetailMessage(message: string): string {
  const trimmed = message.trim()
  return MESSAGES.find(([re]) => re.test(trimmed))?.[1] ?? message
}

/** Form target of the mapping (the parts of react-hook-form it uses). */
export interface SettingsErrorTarget<T extends FieldValues> {
  setError: UseFormSetError<T>
  getValues: () => T
}

/** True when the dotted `path` ("instance.name") exists in `values`. */
function hasPath(values: unknown, path: string): boolean {
  let current = values
  for (const part of path.split('.')) {
    if (current === null || typeof current !== 'object' || !(part in current)) return false
    current = (current as Record<string, unknown>)[part]
  }
  return true
}

/**
 * Puts a 422's details on the settings fields (wire keys are the form's
 * dotted paths), localised. Returns false when nothing matched, so the
 * caller rethrows to <Form>, which shows the rest as the root error.
 */
export function applySettingsErrorToForm<T extends FieldValues>(
  error: unknown,
  form: SettingsErrorTarget<T>,
): boolean {
  if (!isApiError(error) || !error.isValidationError) return false
  const values = form.getValues()
  const entries = Object.entries(error.details)
  if (entries.length === 0 || !entries.every(([key]) => hasPath(values, key))) return false
  entries.forEach(([key, message], i) =>
    form.setError(
      key as Path<T>,
      { type: 'server', message: settingsDetailMessage(message) },
      { shouldFocus: i === 0 },
    ),
  )
  return true
}
