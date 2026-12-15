import type { SchemaContext, SchemaField, SecretValue } from './types'

/** Password fields are always secret, whatever the `secret` flag says. */
export function isSecretField(field: Pick<SchemaField, 'secret' | 'type'>): boolean {
  return field.secret || field.type === 'password'
}

/** Initial state of a secret: configured secrets are kept, others wait for a value. */
export function initialSecretValue(key: string, ctx: SchemaContext): SecretValue {
  const configured = ctx.mode === 'edit' && ctx.configuredSecrets.includes(key)
  return { mode: configured ? 'keep' : 'replace', value: '' }
}

/** True when the server already stores a value for this secret. */
export function isSecretConfigured(key: string, ctx: SchemaContext): boolean {
  return ctx.mode === 'edit' && ctx.configuredSecrets.includes(key)
}

/**
 * The secret as the request treats it. A stored secret that must be entered
 * again (see credentialRetarget) can be neither kept nor removed: whatever
 * mode it was left in, its typed value replaces it.
 */
export function effectiveSecret(secret: SecretValue, reenter: boolean): SecretValue {
  return reenter ? { mode: 'replace', value: secret.value } : secret
}

/**
 * i18n key of the validation error of a secret, or null when it is valid.
 * Rules: "keep" needs a stored value; "clear" is refused for required
 * secrets; "replace" needs text when a value is stored (otherwise the user
 * should cancel) or when the field is required. A secret to enter again
 * (`reenter`) always needs text.
 */
export function secretError(
  field: SchemaField,
  secret: SecretValue,
  ctx: SchemaContext,
  reenter = false,
): string | null {
  if (reenter) return secret.value.trim() === '' ? 'integrations:secret.reenterRequired' : null
  const configured = isSecretConfigured(field.key, ctx)
  switch (secret.mode) {
    case 'keep':
      return configured || !field.required ? null : 'common:validation.required'
    case 'clear':
      return field.required ? 'integrations:secret.cannotClear' : null
    case 'replace':
      if (secret.value.trim() !== '') return null
      if (configured) return 'integrations:secret.replaceEmpty'
      return field.required ? 'common:validation.required' : null
  }
}

/**
 * Secrets of a create or PATCH request (`undefined` when nothing changes).
 * PATCH semantics (docs/api.md §7): provided keys are replaced, missing keys
 * are kept, `""` clears. Keys in `reenter` are sent as replacements.
 */
export function buildSecretsPatch(
  fields: readonly SchemaField[],
  secrets: Readonly<Record<string, SecretValue | undefined>>,
  ctx: SchemaContext,
  reenter: readonly string[] = [],
): Record<string, string> | undefined {
  const out: Record<string, string> = {}
  for (const field of fields) {
    if (!isSecretField(field)) continue
    const raw = secrets[field.key]
    if (!raw) continue
    const secret = effectiveSecret(raw, reenter.includes(field.key))
    const configured = isSecretConfigured(field.key, ctx)
    if (secret.mode === 'clear') {
      if (configured) out[field.key] = ''
      continue
    }
    if (secret.mode === 'replace') {
      // Secrets are sent verbatim (a trailing space can be meaningful), but
      // whitespace-only input counts as empty.
      if (secret.value.trim() !== '') out[field.key] = secret.value
    }
  }
  return Object.keys(out).length > 0 ? out : undefined
}
