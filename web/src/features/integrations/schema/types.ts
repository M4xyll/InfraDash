import type { IntegrationField } from '@/api/types'

/**
 * A field the schema-driven form can render: the server's IntegrationField
 * (GET /integrations/types) or a local definition with the same shape
 * (notification channels). Labels are already localised by the caller.
 */
export type SchemaField = IntegrationField

/**
 * What the user wants to do with a secret:
 * - keep: leave the stored value untouched (omitted from PATCH),
 * - replace: send `value` (on create, every secret starts here),
 * - clear: send "" so the server forgets it (optional secrets only).
 */
export type SecretMode = 'keep' | 'replace' | 'clear'

/** Form state of one secret field. */
export interface SecretValue {
  mode: SecretMode
  value: string
}

/** Value held by a non-secret field, by field type. */
export type ConfigValue = string | number | boolean | string[] | null

/** The part of a form generated from a field list. */
export interface SchemaFormValues {
  config: Record<string, ConfigValue>
  secrets: Record<string, SecretValue>
}

/** create: nothing is stored yet; edit: PATCH semantics apply to secrets. */
export type SchemaFormMode = 'create' | 'edit'

/** Context needed to build schemas and payloads. */
export interface SchemaContext {
  mode: SchemaFormMode
  /** Keys of secret fields that currently hold a value (`secret_fields_set`). */
  configuredSecrets: readonly string[]
  /**
   * Stored config of the integration being edited. When set, changing a
   * credential target (a `url` field) means every stored secret must be
   * entered again (docs/api.md §8, see `credentialRetarget`). Notification
   * channels have no such rule and leave it unset.
   */
  storedConfig?: Readonly<Record<string, unknown>>
}
