import type { FieldError } from 'react-hook-form'
import i18n from 'i18next'

/**
 * Message of a field error. zod messages written as i18n keys
 * ("common:validation.required") are translated; plain text is kept.
 */
export function fieldErrorMessage(error: FieldError | undefined): string | undefined {
  if (!error) return undefined
  const message = error.message ?? ''
  if (!message) return i18n.t('common:validation.invalid')
  return message.includes(':') && i18n.exists(message) ? i18n.t(message) : message
}
