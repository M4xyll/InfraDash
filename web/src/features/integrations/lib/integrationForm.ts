import type {
  CreateIntegrationRequest,
  Integration,
  IntegrationType,
  UpdateIntegrationRequest,
} from '@/api/types'
import { z } from '@/lib/zod'

import {
  buildConfigPayload,
  buildDefaultValues,
  buildErrorFieldMap,
  buildSchemaFormSchema,
} from '../schema/fieldSchema'
import { credentialRetarget } from '../schema/retarget'
import { buildSecretsPatch } from '../schema/secrets'
import type { SchemaContext, SchemaFormValues } from '../schema/types'

/** Server bounds of `sync_interval_seconds` (CHECK constraint, default 60). */
export const SYNC_INTERVAL = { min: 15, max: 86_400, default: 60 } as const

const NAME_MAX = 100

/** Values of the create/edit sheet: fixed fields plus the generated ones. */
export interface IntegrationFormValues extends SchemaFormValues {
  name: string
  enabled: boolean
  sync_interval_seconds: number | null
}

/**
 * Context of the form: what is stored server-side for this integration. The
 * stored config turns on the credential-target rule (credentialRetarget).
 */
export function integrationContext(integration: Integration | null): SchemaContext {
  return integration
    ? {
        mode: 'edit',
        configuredSecrets: integration.secret_fields_set,
        storedConfig: integration.config,
      }
    : { mode: 'create', configuredSecrets: [] }
}

/** zod schema of the whole sheet for one integration type. */
export function buildIntegrationSchema(type: IntegrationType, ctx: SchemaContext) {
  const interval = z
    .number({ error: 'common:validation.number' })
    .nullable()
    .refine((n) => n === null || !Number.isNaN(n), 'common:validation.number')
    .refine((n) => n === null || Number.isInteger(n), 'common:validation.integer')
    .refine((n) => n === null || n >= SYNC_INTERVAL.min, 'common:validation.tooSmall')
    .refine((n) => n === null || n <= SYNC_INTERVAL.max, 'common:validation.tooLarge')
    .refine((n) => !type.supports_sync || n !== null, 'common:validation.required')
  return buildSchemaFormSchema(type.fields, ctx).extend({
    name: z
      .string()
      .trim()
      .min(1, 'common:validation.required')
      .max(NAME_MAX, 'common:validation.tooLong'),
    enabled: z.boolean(),
    sync_interval_seconds: interval,
  })
}

/** Initial values: the stored integration in edit mode, defaults otherwise. */
export function buildIntegrationDefaults(
  type: IntegrationType,
  integration: Integration | null,
): IntegrationFormValues {
  const ctx = integrationContext(integration)
  const generated = buildDefaultValues(type.fields, ctx, integration?.config ?? {})
  return {
    ...generated,
    name: integration?.name ?? type.name,
    enabled: integration?.enabled ?? true,
    sync_interval_seconds: integration?.sync_interval_seconds ?? SYNC_INTERVAL.default,
  }
}

/** `POST /integrations` body. */
export function buildCreateIntegrationRequest(
  type: IntegrationType,
  values: IntegrationFormValues,
): CreateIntegrationRequest {
  const ctx = integrationContext(null)
  const body: CreateIntegrationRequest = {
    type: type.type,
    name: values.name.trim(),
    config: buildConfigPayload(type.fields, values.config, ctx),
    enabled: values.enabled,
  }
  const secrets = buildSecretsPatch(type.fields, values.secrets, ctx)
  if (secrets) body.secrets = secrets
  if (type.supports_sync && values.sync_interval_seconds !== null)
    body.sync_interval_seconds = values.sync_interval_seconds
  return body
}

/**
 * `PATCH /integrations/{id}` body. The whole non-secret config is sent so the
 * server ends with exactly what the form shows; secrets follow PATCH
 * semantics (only replaced or cleared keys are sent), except that every
 * stored secret is sent again when a credential target changed.
 */
export function buildUpdateIntegrationRequest(
  type: IntegrationType,
  integration: Integration,
  values: IntegrationFormValues,
): UpdateIntegrationRequest {
  const ctx = integrationContext(integration)
  const body: UpdateIntegrationRequest = {
    name: values.name.trim(),
    config: buildConfigPayload(type.fields, values.config, ctx),
    enabled: values.enabled,
  }
  const reenter = credentialRetarget(type.fields, ctx, values.config).secrets
  const secrets = buildSecretsPatch(type.fields, values.secrets, ctx, reenter)
  if (secrets) body.secrets = secrets
  if (type.supports_sync && values.sync_interval_seconds !== null)
    body.sync_interval_seconds = values.sync_interval_seconds
  return body
}

const FIXED_KEYS = new Set(['type', 'name', 'enabled', 'sync_interval_seconds'])

/**
 * API 422 keys → form paths. Fixed fields already match their path; a
 * generated field whose bare key collides with one of them keeps only its
 * prefixed aliases ("config.name") so it cannot steal the fixed field's error.
 */
export function integrationErrorFieldMap(type: IntegrationType): Record<string, string> {
  const map = buildErrorFieldMap(type.fields)
  for (const key of FIXED_KEYS) delete map[key]
  return map
}
