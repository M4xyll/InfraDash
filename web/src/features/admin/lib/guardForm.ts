import type { TFunction } from 'i18next'
import type { FieldValues, Path, UseFormReturn } from 'react-hook-form'

import { classifyGuardError, guardField } from './guardErrors'

/**
 * Puts a recognised guard error on the form: conflicts on a field (email
 * taken...) under that field, other guards (last admin, exceeding your own
 * permissions) as the form's root error. Returns false for other errors, so
 * the caller can rethrow them to the generic <Form> handling (422 mapping).
 */
export function applyGuardErrorToForm<T extends FieldValues>(
  error: unknown,
  form: Pick<UseFormReturn<T>, 'setError' | 'getValues'>,
  t: TFunction,
): boolean {
  const issue = classifyGuardError(error)
  if (!issue) return false
  const field = guardField(issue)
  const values = form.getValues() as Record<string, unknown>
  if (field && field in values) {
    form.setError(
      field as Path<T>,
      { type: 'server', message: `admin:guard.${issue}.field` },
      {
        shouldFocus: true,
      },
    )
    return true
  }
  form.setError('root.server', {
    type: 'server',
    message: `${t(`admin:guard.${issue}.title`)} ${t(`admin:guard.${issue}.description`)}`,
  })
  return true
}
