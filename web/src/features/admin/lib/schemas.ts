import { z } from '@/lib/zod'

import { zs } from '@/components/forms/schemas'
import { USERNAME_RE } from '@/features/auth/schemas'
import { PASSWORD_POLICY } from '@/features/auth/lib/passwordStrength'

import { EXPIRY_LIMITS, EXPIRY_PRESETS } from './tokens'

/** Server field limits (internal/server/modules/users/validate.go, auth). */
export const ADMIN_LIMITS = {
  email: 254,
  displayName: 128,
  roleName: 64,
  roleDescription: 512,
  tokenName: 64,
} as const

const password = () =>
  z
    .string()
    .min(PASSWORD_POLICY.minLength, 'admin:validation.passwordTooShort')
    .max(PASSWORD_POLICY.maxLength, 'common:validation.tooLong')

/** Server policy: the password must differ from the username and the email. */
function matchesIdentity(pw: string, identity: readonly string[]): boolean {
  const lower = pw.toLowerCase()
  return (
    lower !== '' && identity.some((id) => id.trim() !== '' && id.trim().toLowerCase() === lower)
  )
}

const identityFields = {
  email: zs.email().max(ADMIN_LIMITS.email, 'common:validation.tooLong'),
  username: z.string().trim().regex(USERNAME_RE, 'admin:validation.username'),
  display_name: zs.optionalString(ADMIN_LIMITS.displayName),
  role_id: z.string().min(1, 'admin:validation.roleRequired'),
}

/** Create-user sheet. */
export const createUserSchema = z
  .object({
    ...identityFields,
    password: password(),
    must_change_password: z.boolean(),
  })
  .superRefine((v, ctx) => {
    if (matchesIdentity(v.password, [v.username, v.email])) {
      ctx.addIssue({
        code: 'custom',
        path: ['password'],
        message: 'admin:validation.passwordIdentity',
      })
    }
  })
export type CreateUserValues = z.input<typeof createUserSchema>

/** Edit-user sheet (password and state have their own actions). */
export const editUserSchema = z.object(identityFields)
export type EditUserValues = z.input<typeof editUserSchema>

/** Reset-password dialog; `identity` = the target's username and email. */
export function resetPasswordSchema(identity: readonly string[]) {
  return z
    .object({
      new_password: password(),
      confirm_password: z.string(),
      must_change_password: z.boolean(),
    })
    .superRefine((v, ctx) => {
      if (v.new_password !== v.confirm_password) {
        ctx.addIssue({
          code: 'custom',
          path: ['confirm_password'],
          message: 'admin:validation.passwordMismatch',
        })
      }
      if (matchesIdentity(v.new_password, identity)) {
        ctx.addIssue({
          code: 'custom',
          path: ['new_password'],
          message: 'admin:validation.passwordIdentity',
        })
      }
    })
}
export type ResetPasswordValues = z.input<ReturnType<typeof resetPasswordSchema>>

/** Role editor. */
export const roleSchema = z.object({
  name: zs.requiredString(ADMIN_LIMITS.roleName),
  description: zs.optionalString(ADMIN_LIMITS.roleDescription),
  permissions: z.array(z.string()),
})
export type RoleValues = z.input<typeof roleSchema>

/** Create-token dialog. Kiosk tokens get `overview:read` from the server. */
export const tokenSchema = z
  .object({
    name: zs.requiredString(ADMIN_LIMITS.tokenName),
    kind: z.enum(['api', 'kiosk']),
    permissions: z.array(z.string()),
    expiry: z.enum(EXPIRY_PRESETS),
    custom_days: zs.nullableNumber({ min: EXPIRY_LIMITS.min, max: EXPIRY_LIMITS.max, int: true }),
  })
  .superRefine((v, ctx) => {
    if (v.kind === 'api' && v.permissions.length === 0) {
      ctx.addIssue({
        code: 'custom',
        path: ['permissions'],
        message: 'admin:validation.permissionsRequired',
      })
    }
    if (v.expiry === 'custom' && v.custom_days === null) {
      ctx.addIssue({
        code: 'custom',
        path: ['custom_days'],
        message: 'common:validation.required',
      })
    }
  })
export type TokenValues = z.input<typeof tokenSchema>
