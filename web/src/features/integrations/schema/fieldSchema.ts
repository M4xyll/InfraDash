import { z } from '@/lib/zod'

import { credentialRetarget } from './retarget'
import { effectiveSecret, initialSecretValue, isSecretField, secretError } from './secrets'
import { parseStringList } from './stringList'
import type {
  ConfigValue,
  SchemaContext,
  SchemaField,
  SchemaFormValues,
  SecretValue,
} from './types'

const HTTP_URL_RE = /^https?:\/\/[^\s/?#]+[^\s]*$/i
const MAX_TEXT = 10_000

/** True for an absolute http(s) URL. */
export function isHttpUrl(value: string): boolean {
  return HTTP_URL_RE.test(value.trim())
}

/** Field types the generator knows; anything else renders as a text input. */
export type KnownFieldType = SchemaField['type']

/** How a field is edited, after the `secret` flag and unknown types are resolved. */
export type FieldControl =
  | 'text'
  | 'url'
  | 'number'
  | 'boolean'
  | 'select'
  | 'string_list'
  | 'textarea'
  | 'secret'
  | 'secret_textarea'

/** Control used for a field. Unknown future types degrade to a text input. */
export function fieldControl(field: Pick<SchemaField, 'type' | 'secret'>): FieldControl {
  if (isSecretField(field)) return field.type === 'textarea' ? 'secret_textarea' : 'secret'
  switch (field.type) {
    case 'url':
    case 'number':
    case 'boolean':
    case 'select':
    case 'string_list':
    case 'textarea':
      return field.type
    default:
      return 'text'
  }
}

/** Coerces a stored or default value to what the field's control holds. */
export function toInputValue(field: SchemaField, raw: unknown): ConfigValue {
  switch (fieldControl(field)) {
    case 'number': {
      if (typeof raw === 'number' && Number.isFinite(raw)) return raw
      if (typeof raw === 'string' && raw.trim() !== '' && Number.isFinite(Number(raw)))
        return Number(raw)
      return null
    }
    case 'boolean':
      return raw === true || raw === 'true'
    case 'string_list':
      if (Array.isArray(raw)) return raw.filter((v) => v !== null && v !== undefined).map(String)
      if (typeof raw === 'string') return parseStringList(raw)
      return []
    default:
      if (raw === null || raw === undefined) return ''
      return typeof raw === 'string' ? raw : JSON.stringify(raw)
  }
}

/**
 * Initial form values: stored config in edit mode (falling back to the
 * field default), defaults on create; secrets follow `initialSecretValue`.
 */
export function buildDefaultValues(
  fields: readonly SchemaField[],
  ctx: SchemaContext,
  stored: Readonly<Record<string, unknown>> = {},
): SchemaFormValues {
  const config: Record<string, ConfigValue> = {}
  const secrets: Record<string, SecretValue> = {}
  for (const field of fields) {
    if (isSecretField(field)) {
      secrets[field.key] = initialSecretValue(field.key, ctx)
      continue
    }
    const hasStored = ctx.mode === 'edit' && Object.hasOwn(stored, field.key)
    config[field.key] = toInputValue(field, hasStored ? stored[field.key] : field.default)
  }
  return { config, secrets }
}

function textSchema(field: SchemaField) {
  const base = z.string().trim().max(MAX_TEXT, 'common:validation.tooLong')
  const required = field.required ? base.min(1, 'common:validation.required') : base
  if (fieldControl(field) === 'url')
    return required.refine((v) => v === '' || isHttpUrl(v), 'common:validation.url')
  if (fieldControl(field) === 'select' && field.options && field.options.length > 0) {
    const allowed = new Set(field.options.map((o) => o.value))
    return required.refine((v) => v === '' || allowed.has(v), 'common:validation.invalid')
  }
  return required
}

/** zod schema of one non-secret field (input shape = control value). */
export function configFieldSchema(field: SchemaField): z.ZodType<ConfigValue> {
  switch (fieldControl(field)) {
    case 'number':
      return z
        .number({ error: 'common:validation.number' })
        .nullable()
        .refine((n) => n === null || !Number.isNaN(n), 'common:validation.number')
        .refine((n) => !field.required || n !== null, 'common:validation.required')
    case 'boolean':
      return z.boolean()
    case 'string_list': {
      const list = z.array(z.string().trim().min(1).max(MAX_TEXT, 'common:validation.tooLong'))
      return field.required ? list.min(1, 'common:validation.required') : list
    }
    default:
      return textSchema(field)
  }
}

/**
 * i18n key of the validation error of a secret (secretError, plus the URL
 * format of URL-typed secrets), or null when it is valid.
 */
export function secretIssue(
  field: SchemaField,
  secret: SecretValue,
  ctx: SchemaContext,
  reenter = false,
): string | null {
  const error = secretError(field, secret, ctx, reenter)
  if (error) return error
  const typed = effectiveSecret(secret, reenter)
  return field.type === 'url' &&
    typed.mode === 'replace' &&
    typed.value.trim() !== '' &&
    !isHttpUrl(typed.value)
    ? 'common:validation.url'
    : null
}

const SECRET_SHAPE = z.object({ mode: z.enum(['keep', 'replace', 'clear']), value: z.string() })

/**
 * zod schema of `{ config, secrets }` for a field list. Rebuild it when the
 * fields or the set of stored secrets change. Secrets are checked against
 * the whole form, since editing a credential target (credentialRetarget)
 * changes what they require; their errors land on `secrets.<key>.value`.
 */
export function buildSchemaFormSchema(fields: readonly SchemaField[], ctx: SchemaContext) {
  const config: Record<string, z.ZodType<ConfigValue>> = {}
  const secrets: Record<string, typeof SECRET_SHAPE> = {}
  for (const field of fields) {
    if (isSecretField(field)) secrets[field.key] = SECRET_SHAPE
    else config[field.key] = configFieldSchema(field)
  }
  const secretFields = fields.filter(isSecretField)
  return z
    .object({ config: z.object(config), secrets: z.object(secrets) })
    .superRefine((values, issue) => {
      const reenter = credentialRetarget(fields, ctx, values.config).secrets
      for (const field of secretFields) {
        const secret = values.secrets[field.key]
        if (!secret) continue
        const message = secretIssue(field, secret, ctx, reenter.includes(field.key))
        if (message) {
          issue.addIssue({ code: 'custom', path: ['secrets', field.key, 'value'], message })
        }
      }
    })
}

/**
 * Non-secret config sent to the API. Text is trimmed; empty optional values
 * are omitted on create and sent explicitly on edit ("" / null / []), so a
 * PATCH clears them whether the server merges or replaces `config`.
 */
export function buildConfigPayload(
  fields: readonly SchemaField[],
  values: Readonly<Record<string, ConfigValue | undefined>>,
  ctx: Pick<SchemaContext, 'mode'>,
): Record<string, unknown> {
  const out: Record<string, unknown> = {}
  for (const field of fields) {
    if (isSecretField(field)) continue
    const value = values[field.key]
    const control = fieldControl(field)
    if (control === 'boolean') {
      out[field.key] = value === true
      continue
    }
    if (control === 'number') {
      const n = typeof value === 'number' && Number.isFinite(value) ? value : null
      if (n !== null || ctx.mode === 'edit') out[field.key] = n
      continue
    }
    if (control === 'string_list') {
      const list = Array.isArray(value) ? value.map((s) => s.trim()).filter(Boolean) : []
      if (list.length > 0 || ctx.mode === 'edit') out[field.key] = list
      continue
    }
    const text = typeof value === 'string' ? value.trim() : ''
    if (text !== '' || ctx.mode === 'edit') out[field.key] = text
  }
  return out
}

/**
 * Maps API 422 detail keys to form paths: "base_url" and "config.base_url"
 * → "config.base_url"; "token_secret" and "secrets.token_secret" →
 * "secrets.token_secret.value".
 */
export function buildErrorFieldMap(
  fields: readonly SchemaField[],
  prefix = '',
): Record<string, string> {
  const map: Record<string, string> = {}
  for (const field of fields) {
    const target = isSecretField(field)
      ? `${prefix}secrets.${field.key}.value`
      : `${prefix}config.${field.key}`
    map[field.key] = target
    map[`config.${field.key}`] = target
    map[`secrets.${field.key}`] = target
  }
  return map
}
