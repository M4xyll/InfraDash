import { z } from '@/lib/zod'

import { zs } from '@/components/forms/schemas'

import { PASSWORD_POLICY } from './lib/passwordStrength'

const password = () =>
  z
    .string()
    .min(PASSWORD_POLICY.minLength, 'auth:validation.passwordTooShort')
    .max(PASSWORD_POLICY.maxLength, 'common:validation.tooLong')

/** `/login` form. */
export const loginSchema = z.object({
  login: zs.requiredString(254),
  password: z
    .string()
    .min(1, 'common:validation.required')
    .max(PASSWORD_POLICY.maxLength, 'common:validation.tooLong'),
})
export type LoginValues = z.input<typeof loginSchema>

/** Recovery codes look like "abcd-efgh-23" (base32, dash optional). */
export const RECOVERY_CODE_RE = /^[a-z2-7]{4}-?[a-z2-7]{4}-?[a-z2-7]{2}$/

export const recoveryCodeSchema = z.object({
  code: z
    .string()
    .trim()
    .toLowerCase()
    .min(1, 'common:validation.required')
    .regex(RECOVERY_CODE_RE, 'auth:validation.recoveryCode'),
})
export type RecoveryCodeValues = z.input<typeof recoveryCodeSchema>

/** Mirrors the server username rule (3–32 of letters, digits, ".", "_", "-"). */
export const USERNAME_RE = /^[A-Za-z0-9._-]{3,32}$/

/** `/setup` step 1: the one-time token printed in the server logs. */
export const setupTokenSchema = z.object({
  setup_token: z
    .string()
    .trim()
    .min(1, 'auth:validation.setupTokenRequired')
    .max(256, 'common:validation.tooLong'),
})
export type SetupTokenValues = z.input<typeof setupTokenSchema>

/** `/setup` step 2: the first administrator. */
export const setupAccountSchema = z
  .object({
    email: zs.email().max(254, 'common:validation.tooLong'),
    username: z.string().trim().regex(USERNAME_RE, 'auth:validation.username'),
    display_name: zs.optionalString(128),
    password: password(),
    confirm_password: z.string(),
  })
  .superRefine((v, ctx) => {
    if (v.password !== v.confirm_password) {
      ctx.addIssue({
        code: 'custom',
        path: ['confirm_password'],
        message: 'auth:validation.passwordMismatch',
      })
    }
    const lower = v.password.toLowerCase()
    if (
      lower &&
      (lower === v.username.trim().toLowerCase() || lower === v.email.trim().toLowerCase())
    ) {
      ctx.addIssue({
        code: 'custom',
        path: ['password'],
        message: 'auth:validation.passwordIdentity',
      })
    }
  })
export type SetupAccountValues = z.input<typeof setupAccountSchema>

/** `/setup` step 3: instance name and language. */
export const setupInstanceSchema = z.object({
  instance_name: zs.requiredString(64),
  locale: z.enum(['en', 'fr']),
})
export type SetupInstanceValues = z.input<typeof setupInstanceSchema>

/** Wizard step owning each `POST /setup` field (for 422 details). */
export const SETUP_FIELD_STEP: Record<string, 0 | 1 | 2> = {
  setup_token: 0,
  email: 1,
  username: 1,
  display_name: 1,
  password: 1,
  instance_name: 2,
  locale: 2,
}

/** Change-password dialog. */
export function changePasswordSchema(identity: readonly string[]) {
  return z
    .object({
      current_password: z.string().min(1, 'common:validation.required'),
      new_password: password(),
      confirm_password: z.string(),
    })
    .superRefine((v, ctx) => {
      if (v.new_password !== v.confirm_password) {
        ctx.addIssue({
          code: 'custom',
          path: ['confirm_password'],
          message: 'auth:validation.passwordMismatch',
        })
      }
      if (v.new_password && v.new_password === v.current_password) {
        ctx.addIssue({
          code: 'custom',
          path: ['new_password'],
          message: 'auth:validation.passwordUnchanged',
        })
      }
      const lower = v.new_password.toLowerCase()
      if (identity.some((id) => id && id.toLowerCase() === lower)) {
        ctx.addIssue({
          code: 'custom',
          path: ['new_password'],
          message: 'auth:validation.passwordIdentity',
        })
      }
    })
}
export type ChangePasswordValues = z.input<ReturnType<typeof changePasswordSchema>>
