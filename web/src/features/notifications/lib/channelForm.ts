import type {
  CreateNotificationChannelRequest,
  NotificationChannel,
  NotificationEvent,
  NotificationType,
  UpdateNotificationChannelRequest,
} from '@/api/types'
import {
  buildConfigPayload,
  buildDefaultValues,
  buildErrorFieldMap,
  buildSchemaFormSchema,
} from '@/features/integrations/schema/fieldSchema'
import { buildSecretsPatch } from '@/features/integrations/schema/secrets'
import type { SchemaContext, SchemaFormValues } from '@/features/integrations/schema/types'
import { z } from '@/lib/zod'

import { rawChannelFields } from './channelTypes'
import { ALL_EVENTS, DEFAULT_EVENTS, normalizeEvents } from './events'

const NAME_MAX = 100

/** Values of the channel sheet. The type is chosen outside the form. */
export interface ChannelFormValues extends SchemaFormValues {
  name: string
  enabled: boolean
  events: NotificationEvent[]
}

/** What survives a type switch while creating a channel. */
export type ChannelCarry = Pick<ChannelFormValues, 'name' | 'enabled' | 'events'>

/** Secrets context of a channel (create: nothing stored yet). */
export function channelContext(channel: NotificationChannel | null): SchemaContext {
  return channel
    ? { mode: 'edit', configuredSecrets: channel.secret_fields_set }
    : { mode: 'create', configuredSecrets: [] }
}

/** zod schema of the form for one channel type. */
export function buildChannelSchema(type: NotificationType, ctx: SchemaContext) {
  return buildSchemaFormSchema(rawChannelFields(type), ctx).extend({
    name: z
      .string()
      .trim()
      .min(1, 'common:validation.required')
      .max(NAME_MAX, 'common:validation.tooLong'),
    enabled: z.boolean(),
    events: z
      .array(z.enum(ALL_EVENTS as [NotificationEvent, ...NotificationEvent[]]))
      .min(1, 'notifications:form.eventsRequired'),
  })
}

/** Initial values: the channel being edited, or a new one with default events. */
export function buildChannelDefaults(
  type: NotificationType,
  channel: NotificationChannel | null,
  carry?: Partial<ChannelCarry>,
): ChannelFormValues {
  const ctx = channelContext(channel)
  return {
    ...buildDefaultValues(rawChannelFields(type), ctx, channel?.config ?? {}),
    name: carry?.name ?? channel?.name ?? '',
    enabled: carry?.enabled ?? channel?.enabled ?? true,
    events: carry?.events ?? (channel ? normalizeEvents(channel.events) : [...DEFAULT_EVENTS]),
  }
}

/** `POST /notifications/channels` body. */
export function buildCreateChannelRequest(
  type: NotificationType,
  values: ChannelFormValues,
): CreateNotificationChannelRequest {
  const fields = rawChannelFields(type)
  const ctx = channelContext(null)
  const body: CreateNotificationChannelRequest = {
    name: values.name.trim(),
    type,
    config: buildConfigPayload(fields, values.config, ctx),
    events: values.events,
    enabled: values.enabled,
  }
  const secrets = buildSecretsPatch(fields, values.secrets, ctx)
  if (secrets) body.secrets = secrets
  return body
}

/**
 * `PATCH /notifications/channels/{id}` body. Events the UI does not know
 * (added by a newer server) are kept so saving never drops them silently.
 */
export function buildUpdateChannelRequest(
  channel: NotificationChannel,
  values: ChannelFormValues,
): UpdateNotificationChannelRequest {
  const fields = rawChannelFields(channel.type)
  const ctx = channelContext(channel)
  const unknown = channel.events.filter((e) => !ALL_EVENTS.includes(e))
  const body: UpdateNotificationChannelRequest = {
    name: values.name.trim(),
    config: buildConfigPayload(fields, values.config, ctx),
    events: [...values.events, ...unknown],
    enabled: values.enabled,
  }
  const secrets = buildSecretsPatch(fields, values.secrets, ctx)
  if (secrets) body.secrets = secrets
  return body
}

/** API 422 keys → form paths ("webhook_url" → "secrets.webhook_url.value"). */
export function channelErrorFieldMap(type: NotificationType): Record<string, string> {
  const map = buildErrorFieldMap(rawChannelFields(type))
  for (const key of ['name', 'type', 'enabled', 'events']) delete map[key]
  return map
}
