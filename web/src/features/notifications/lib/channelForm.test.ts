import { describe, expect, it } from 'vitest'

import type { NotificationChannel } from '@/api/types'

import {
  buildChannelDefaults,
  buildChannelSchema,
  buildCreateChannelRequest,
  buildUpdateChannelRequest,
  channelContext,
  channelErrorFieldMap,
} from './channelForm'
import { channelFields } from './channelTypes'
import { ALL_EVENTS, normalizeEvents, selectionState, setEvents, toggleEvent } from './events'

const telegram: NotificationChannel = {
  id: 'c1',
  name: 'On-call',
  type: 'telegram',
  config: { chat_id: '-100123' },
  secret_fields_set: ['bot_token'],
  events: ['asset.down', 'monitor.down'],
  enabled: true,
  last_sent_at: null,
  last_error: '',
  created_at: '2026-12-01T10:00:00Z',
  updated_at: '2026-12-01T10:00:00Z',
}

describe('event selection', () => {
  const assets = ['asset.down', 'asset.up', 'asset.degraded'] as const

  it('reports group state', () => {
    expect(selectionState([], assets)).toBe(false)
    expect(selectionState(['asset.down'], assets)).toBe('indeterminate')
    expect(selectionState([...assets, 'backup.failed'], assets)).toBe(true)
  })

  it('selects and clears groups, keeping display order', () => {
    expect(setEvents(['backup.failed'], assets, true)).toEqual([
      'asset.down',
      'asset.up',
      'asset.degraded',
      'backup.failed',
    ])
    expect(setEvents([...assets, 'ddos.started'], assets, false)).toEqual(['ddos.started'])
    expect(setEvents([], ALL_EVENTS, true)).toEqual(ALL_EVENTS)
  })

  it('toggles one event', () => {
    expect(toggleEvent(['asset.up'], 'asset.down')).toEqual(['asset.down', 'asset.up'])
    expect(toggleEvent(['asset.up'], 'asset.up')).toEqual([])
  })

  it('normalises API lists', () => {
    expect(normalizeEvents(['monitor.up', 'asset.down', 'asset.down', 'future.event'])).toEqual([
      'asset.down',
      'monitor.up',
    ])
  })
})

describe('channel fields', () => {
  it('describes each type with localised labels', () => {
    const labels: Record<string, string> = {
      'notifications:fields.telegram.chat_id.label': 'Chat ID',
      'notifications:fields.telegram.chat_id.help': 'Help',
    }
    const fields = channelFields('telegram', (k) => labels[k])
    expect(fields.map((f) => [f.key, f.secret, f.label])).toEqual([
      ['chat_id', false, 'Chat ID'],
      ['bot_token', true, 'bot_token'],
    ])
    expect(fields[0]?.help).toBe('Help')
  })
})

describe('channel form', () => {
  it('starts a new channel with the default events and empty secrets', () => {
    const values = buildChannelDefaults('discord', null)
    expect(values.events).toContain('asset.down')
    expect(values.secrets).toEqual({ webhook_url: { mode: 'replace', value: '' } })
    expect(values.config).toEqual({})
  })

  it('carries name, events and enabled across a type switch', () => {
    const values = buildChannelDefaults('slack', null, {
      name: 'Ops',
      events: ['ddos.started'],
      enabled: false,
    })
    expect(values).toMatchObject({ name: 'Ops', events: ['ddos.started'], enabled: false })
    expect(values.secrets).toEqual({ webhook_url: { mode: 'replace', value: '' } })
  })

  it('validates name, events, URL secrets and Telegram settings', () => {
    const discord = buildChannelSchema('discord', channelContext(null))
    const result = discord.safeParse({
      ...buildChannelDefaults('discord', null),
      events: [],
      secrets: { webhook_url: { mode: 'replace', value: 'not a url' } },
    })
    // Secrets are checked against the whole form, so their issues come last.
    expect(result.error?.issues.map((i) => [i.path.join('.'), i.message])).toEqual([
      ['name', 'common:validation.required'],
      ['events', 'notifications:form.eventsRequired'],
      ['secrets.webhook_url.value', 'common:validation.url'],
    ])

    const tg = buildChannelSchema('telegram', channelContext(telegram))
    expect(tg.safeParse(buildChannelDefaults('telegram', telegram)).success).toBe(true)
  })

  it('creates a webhook channel with secrets only for provided values', () => {
    const values = buildChannelDefaults('webhook', null)
    values.name = ' Pager '
    values.secrets.url = { mode: 'replace', value: 'https://hooks.example.com/x' }
    expect(buildCreateChannelRequest('webhook', values)).toEqual({
      name: 'Pager',
      type: 'webhook',
      config: {},
      events: values.events,
      enabled: true,
      secrets: { url: 'https://hooks.example.com/x' },
    })
  })

  it('patches a channel: kept secrets omitted, cleared ones sent as ""', () => {
    const webhook: NotificationChannel = {
      ...telegram,
      type: 'webhook',
      config: {},
      secret_fields_set: ['url', 'signing_secret'],
    }
    const values = buildChannelDefaults('webhook', webhook)
    values.secrets.signing_secret = { mode: 'clear', value: '' }
    expect(buildUpdateChannelRequest(webhook, values)).toEqual({
      name: 'On-call',
      config: {},
      events: ['asset.down', 'monitor.down'],
      enabled: true,
      secrets: { signing_secret: '' },
    })
  })

  it('keeps events unknown to this UI when saving', () => {
    const channel = {
      ...telegram,
      events: ['asset.down', 'cert.expiring'],
    } as unknown as NotificationChannel
    const values = buildChannelDefaults('telegram', channel)
    expect(values.events).toEqual(['asset.down'])
    expect(buildUpdateChannelRequest(channel, values).events).toEqual([
      'asset.down',
      'cert.expiring',
    ])
  })

  it('maps API error keys onto secret and config fields', () => {
    const map = channelErrorFieldMap('telegram')
    expect(map.bot_token).toBe('secrets.bot_token.value')
    expect(map['config.chat_id']).toBe('config.chat_id')
  })
})
