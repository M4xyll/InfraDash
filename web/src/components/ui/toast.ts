import i18n from 'i18next'
import { toast } from 'sonner'

import { describeError } from '@/lib/errorMessage'

/**
 * Toast helpers. Keep messages short, in the past tense for results
 * ("Server created"), and reuse the action's verb.
 *
 *   notify.success(t('inventory:toast.created'))
 *   notify.error(error)              // ApiError → localised message
 *   notify.promise(mutation.mutateAsync(v), { loading, success })
 */
export const notify = {
  success(message: string, description?: string) {
    return toast.success(message, { description })
  },
  info(message: string, description?: string) {
    return toast.info(message, { description })
  },
  warning(message: string, description?: string) {
    return toast.warning(message, { description })
  },
  /** Accepts an ApiError, any Error, or a plain message. */
  error(error: unknown, fallbackTitle?: string) {
    if (typeof error === 'string') return toast.error(error)
    const { title, description } = describeError(error, i18n.t.bind(i18n))
    return toast.error(fallbackTitle ?? title, { description: fallbackTitle ? title : description })
  },
  promise<T>(
    promise: Promise<T>,
    messages: { loading: string; success: string | ((value: T) => string); error?: string },
  ) {
    return toast.promise(promise, {
      loading: messages.loading,
      success: messages.success,
      error: (err: unknown) => messages.error ?? describeError(err, i18n.t.bind(i18n)).title,
    })
  },
  dismiss(id?: string | number) {
    toast.dismiss(id)
  },
}
