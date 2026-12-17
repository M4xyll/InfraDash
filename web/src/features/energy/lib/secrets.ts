/**
 * Write-only secrets of power sources and PDUs (passwords, SNMP community).
 * The server never returns them, only `secret_fields_set`; requests merge
 * them: a provided key replaces, `""` clears, a missing key is kept.
 */

/**
 * What the user does with a secret:
 * - keep: leave the stored value (omitted from the request),
 * - replace: send the typed value,
 * - clear: send "" (optional secrets only).
 */
export type SecretMode = 'keep' | 'replace' | 'clear'

/** Form state of one secret. */
export interface SecretValue {
  mode: SecretMode
  value: string
}

/** Initial state: a stored secret is kept, otherwise it waits for a value. */
export function initialSecret(stored: boolean): SecretValue {
  return { mode: stored ? 'keep' : 'replace', value: '' }
}

export interface SecretContext {
  /** The server holds a value that this request would merge with. */
  stored: boolean
  /**
   * The credentials would go to a new destination (URL, host or port
   * changed): the stored value must be typed again, it can be neither kept
   * nor cleared.
   */
  reenter?: boolean
}

/**
 * The mode that applies: without a stored value (a new source, or a type /
 * SNMP version switch that starts from no secrets) or when it must be typed
 * again, the only meaningful choice is to send what was typed.
 */
export function effectiveMode(secret: SecretValue, ctx: SecretContext): SecretMode {
  return !ctx.stored || ctx.reenter ? 'replace' : secret.mode
}

/** Whitespace-only input counts as empty; real values are sent verbatim. */
export function hasValue(secret: SecretValue): boolean {
  return secret.value.trim() !== ''
}

/** Value to send for this secret, or undefined to leave it out of the request. */
export function secretPayload(secret: SecretValue, ctx: SecretContext): string | undefined {
  switch (effectiveMode(secret, ctx)) {
    case 'keep':
      return undefined
    case 'clear':
      return ctx.stored ? '' : undefined
    case 'replace':
      return hasValue(secret) ? secret.value : undefined
  }
}

/**
 * i18n key of the error of a required secret, or null. `stored` decides
 * whether "keep" is possible; a replace without text is refused when a value
 * is stored (the user should keep it instead).
 */
export function requiredSecretError(secret: SecretValue, ctx: SecretContext): string | null {
  const mode = effectiveMode(secret, ctx)
  if (mode === 'keep') return null
  if (mode === 'clear') return 'energy:secret.cannotClear'
  if (hasValue(secret)) return null
  if (ctx.reenter) return 'energy:secret.reenterRequired'
  return ctx.stored ? 'energy:secret.replaceEmpty' : 'common:validation.required'
}

/** UTF-8 length: IPMI limits are in bytes, not characters. */
export function byteLength(value: string): number {
  return new TextEncoder().encode(value).length
}
