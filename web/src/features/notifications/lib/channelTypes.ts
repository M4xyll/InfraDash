import type { NotificationType } from '@/api/types'
import type { SchemaField } from '@/features/integrations/schema/types'

/** Channel types in display order. */
export const CHANNEL_TYPES: readonly NotificationType[] = [
  'webhook',
  'discord',
  'slack',
  'telegram',
  'email',
]

/** A channel field before localisation (labels come from the notifications namespace). */
type ChannelFieldDef = Omit<SchemaField, 'label' | 'help'>

/**
 * Settings per channel type (docs/api.md §7). Webhook URLs and bot tokens
 * are credentials: they are stored encrypted and only sent as secrets.
 */
export const CHANNEL_FIELDS: Record<NotificationType, readonly ChannelFieldDef[]> = {
  webhook: [
    {
      key: 'url',
      type: 'url',
      required: true,
      secret: true,
      placeholder: 'https://hooks.example.com/infradash',
    },
    { key: 'signing_secret', type: 'password', required: false, secret: true },
  ],
  discord: [
    {
      key: 'webhook_url',
      type: 'url',
      required: true,
      secret: true,
      placeholder: 'https://discord.com/api/webhooks/…',
    },
  ],
  slack: [
    {
      key: 'webhook_url',
      type: 'url',
      required: true,
      secret: true,
      placeholder: 'https://hooks.slack.com/services/…',
    },
  ],
  telegram: [
    {
      key: 'chat_id',
      type: 'string',
      required: true,
      secret: false,
      placeholder: '-1001234567890',
    },
    {
      key: 'bot_token',
      type: 'password',
      required: true,
      secret: true,
      placeholder: '123456789:AA…',
    },
  ],
  email: [
    {
      key: 'host',
      type: 'string',
      required: true,
      secret: false,
      placeholder: 'smtp.example.com',
    },
    {
      key: 'port',
      type: 'string',
      required: false,
      secret: false,
      placeholder: '587',
    },
    {
      key: 'username',
      type: 'string',
      required: false,
      secret: false,
    },
    {
      key: 'from',
      type: 'string',
      required: true,
      secret: false,
      placeholder: 'infradash@example.com',
    },
    {
      key: 'to',
      type: 'string',
      required: true,
      secret: false,
      placeholder: 'ops@example.com, oncall@example.com',
    },
    {
      key: 'password',
      type: 'password',
      required: false,
      secret: true,
    },
  ],
}

/** Field definitions of a type, labels resolved through `translate`. */
export function channelFields(
  type: NotificationType,
  translate: (key: string) => string | undefined,
): SchemaField[] {
  return CHANNEL_FIELDS[type].map((def) => {
    const base = `notifications:fields.${type}.${def.key}`
    const field: SchemaField = { ...def, label: translate(`${base}.label`) ?? def.key }
    const help = translate(`${base}.help`)
    if (help) field.help = help
    return field
  })
}

/** Field definitions without labels (schemas and payloads do not need them). */
export function rawChannelFields(type: NotificationType): SchemaField[] {
  return CHANNEL_FIELDS[type].map((def) => ({ ...def, label: def.key }))
}
