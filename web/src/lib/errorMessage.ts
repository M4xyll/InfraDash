import type { TFunction } from 'i18next'

import { isAbortError, isApiError } from '@/api/errors'

export interface ErrorDescription {
  /** Localised, user-facing summary (from the error code). */
  title: string
  /** Server message or details, when they add information. */
  description?: string
}

/**
 * Maps any thrown value to a localised message. API error codes are
 * translated (common:errors.codes.*); the server message is kept as the
 * description for codes where it carries specifics (conflict, validation...).
 */
export function describeError(error: unknown, t: TFunction): ErrorDescription {
  if (isAbortError(error)) return { title: t('common:errors.codes.aborted') }
  if (isApiError(error)) {
    const title = t(`common:errors.codes.${error.code}`, {
      defaultValue: t('common:errors.codes.internal'),
    })
    const specific =
      error.code === 'conflict' ||
      error.code === 'validation_failed' ||
      error.code === 'bad_request' ||
      error.code === 'forbidden'
    const description =
      specific && error.message && error.message !== title ? error.message : undefined
    return { title, description }
  }
  return { title: t('common:errors.unexpected') }
}
