import type { TFunction } from 'i18next'

import { isApiError } from '@/api/errors'
import { describeError, type ErrorDescription } from '@/lib/errorMessage'

/**
 * Server guards of the users/roles/tokens endpoints, recognised so the UI
 * can explain them in the user's language (the server message is English).
 */
export type GuardIssue =
  | 'lastAdmin'
  | 'self'
  | 'exceedsPermissions'
  | 'systemRole'
  | 'roleInUse'
  | 'emailTaken'
  | 'usernameTaken'
  | 'roleNameTaken'

/** Recognises a guard error from its status and message; null otherwise. */
export function classifyGuardError(error: unknown): GuardIssue | null {
  if (!isApiError(error)) return null
  const message = error.message.toLowerCase()
  if (error.status === 403 || error.code === 'forbidden') {
    return message.includes('do not hold') ? 'exceedsPermissions' : null
  }
  if (error.status !== 409 && error.code !== 'conflict') return null
  if (message.includes('administrator')) return 'lastAdmin'
  if (message.includes('your own')) return 'self'
  if (message.includes('system role')) return 'systemRole'
  if (message.includes('still assigned')) return 'roleInUse'
  if (message.includes('role with this name')) return 'roleNameTaken'
  if (message.includes('email')) return 'emailTaken'
  if (message.includes('username')) return 'usernameTaken'
  return null
}

/** Localised title and explanation of any error, guards first. */
export function describeGuardError(error: unknown, t: TFunction): ErrorDescription {
  const issue = classifyGuardError(error)
  if (!issue) return describeError(error, t)
  return {
    title: t(`admin:guard.${issue}.title`),
    description: t(`admin:guard.${issue}.description`),
  }
}

/** Form field a conflict belongs to (create/edit user, role name). */
export function guardField(issue: GuardIssue | null): 'email' | 'username' | 'name' | null {
  if (issue === 'emailTaken') return 'email'
  if (issue === 'usernameTaken') return 'username'
  if (issue === 'roleNameTaken') return 'name'
  return null
}
