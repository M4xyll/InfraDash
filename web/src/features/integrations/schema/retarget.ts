/**
 * docs/api.md §8: "Changing a configuration field that decides where the
 * credentials are sent — any `url` field (Proxmox `base_url`, generic HTTP
 * `url`) — requires every stored secret to be sent again in the same
 * request", otherwise the server answers 422 with `secrets.<key>` details.
 * Secrets are write-only: without this rule, someone allowed to edit an
 * integration could point it at their own host and capture the stored
 * credentials on the next test or sync.
 *
 * The server may also flag other fields of a provider as credential targets;
 * that flag is not part of the API, so those cases surface as the server's
 * 422 errors on the secret fields instead of being anticipated here.
 */
import { isSecretField } from './secrets'
import type { ConfigValue, SchemaContext, SchemaField } from './types'

/** A non-secret `url` field: it decides where the stored secrets are sent. */
export function isCredentialTarget(field: Pick<SchemaField, 'type' | 'secret'>): boolean {
  return field.type === 'url' && !isSecretField(field)
}

/** A value as the server compares it: trimmed text, empty = absent. */
function comparable(value: unknown): string {
  if (value === null || value === undefined) return ''
  return (typeof value === 'string' ? value : JSON.stringify(value)).trim()
}

export interface CredentialRetarget {
  /** Credential targets whose edited value differs from the stored one, in field order. */
  changed: string[]
  /** Stored secrets that must be entered again (none unless a target changed). */
  secrets: string[]
}

const UNCHANGED: CredentialRetarget = { changed: [], secrets: [] }

/**
 * Which stored secrets must be entered again, given the stored config
 * (`ctx.storedConfig`, edit mode only) and the config being edited. Reverting
 * a target to its stored value lifts the requirement.
 */
export function credentialRetarget(
  fields: readonly SchemaField[],
  ctx: SchemaContext,
  config: Readonly<Record<string, ConfigValue | undefined>> | undefined,
): CredentialRetarget {
  const stored = ctx.storedConfig
  if (ctx.mode !== 'edit' || !stored || !config) return UNCHANGED
  const changed = fields
    .filter((f) => isCredentialTarget(f) && comparable(stored[f.key]) !== comparable(config[f.key]))
    .map((f) => f.key)
  if (changed.length === 0) return UNCHANGED
  const secrets = fields
    .filter((f) => isSecretField(f) && ctx.configuredSecrets.includes(f.key))
    .map((f) => f.key)
  return { changed, secrets }
}
