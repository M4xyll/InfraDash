import { describe, expect, it } from 'vitest'

import type { Integration, IntegrationType } from '@/api/types'

import {
  buildCreateIntegrationRequest,
  buildIntegrationDefaults,
  buildIntegrationSchema,
  buildUpdateIntegrationRequest,
  integrationContext,
  integrationErrorFieldMap,
} from './integrationForm'

const proxmox: IntegrationType = {
  type: 'proxmox',
  category: 'hypervisor',
  name: 'Proxmox VE',
  description: '',
  supports_sync: true,
  supports_webhook: false,
  fields: [
    { key: 'base_url', label: 'API URL', type: 'url', required: true, secret: false },
    { key: 'token_id', label: 'Token ID', type: 'string', required: true, secret: false },
    { key: 'token_secret', label: 'Secret', type: 'password', required: true, secret: true },
    {
      key: 'verify_tls',
      label: 'TLS',
      type: 'boolean',
      required: false,
      secret: false,
      default: true,
    },
  ],
}

const webhook: IntegrationType = {
  type: 'ddos_webhook',
  category: 'ddos',
  name: 'Webhook',
  description: '',
  supports_sync: false,
  supports_webhook: true,
  fields: [
    { key: 'signing_secret', label: 'Secret', type: 'password', required: true, secret: true },
  ],
}

const stored: Integration = {
  id: '6f1c',
  type: 'proxmox',
  name: 'PVE Paris',
  config: { base_url: 'https://pve:8006', token_id: 'infradash@pve!sync', verify_tls: false },
  secret_fields_set: ['token_secret'],
  enabled: true,
  sync_interval_seconds: 300,
  status: 'ok',
  last_sync_at: null,
  last_error: '',
  webhook_url: null,
  created_at: '2026-12-01T10:00:00Z',
  updated_at: '2026-12-01T10:00:00Z',
}

describe('integration form', () => {
  it('defaults a new integration to the type name, enabled, 60 s', () => {
    const values = buildIntegrationDefaults(proxmox, null)
    expect(values).toMatchObject({ name: 'Proxmox VE', enabled: true, sync_interval_seconds: 60 })
    expect(values.config.verify_tls).toBe(true)
  })

  it('builds the create body with config and secrets separated', () => {
    const values = buildIntegrationDefaults(proxmox, null)
    values.name = '  PVE Lyon '
    values.config.base_url = 'https://pve-lyon:8006'
    values.config.token_id = 'infradash@pve!sync'
    values.secrets.token_secret = { mode: 'replace', value: 'uuid-secret' }
    expect(buildCreateIntegrationRequest(proxmox, values)).toEqual({
      type: 'proxmox',
      name: 'PVE Lyon',
      config: {
        base_url: 'https://pve-lyon:8006',
        token_id: 'infradash@pve!sync',
        verify_tls: true,
      },
      secrets: { token_secret: 'uuid-secret' },
      enabled: true,
      sync_interval_seconds: 60,
    })
  })

  it('does not send a sync interval for types without sync', () => {
    const values = buildIntegrationDefaults(webhook, null)
    values.secrets.signing_secret = { mode: 'replace', value: 'k' }
    const body = buildCreateIntegrationRequest(webhook, values)
    expect(body).not.toHaveProperty('sync_interval_seconds')
    expect(body.secrets).toEqual({ signing_secret: 'k' })
  })

  it('keeps stored secrets out of a PATCH', () => {
    const values = buildIntegrationDefaults(proxmox, stored)
    expect(values.secrets.token_secret).toEqual({ mode: 'keep', value: '' })
    values.sync_interval_seconds = 120
    const body = buildUpdateIntegrationRequest(proxmox, stored, values)
    expect(body).toEqual({
      name: 'PVE Paris',
      config: {
        base_url: 'https://pve:8006',
        token_id: 'infradash@pve!sync',
        verify_tls: false,
      },
      enabled: true,
      sync_interval_seconds: 120,
    })
  })

  it('validates the fixed fields with the generated ones', () => {
    const ctx = integrationContext(stored)
    const schema = buildIntegrationSchema(proxmox, ctx)
    const values = buildIntegrationDefaults(proxmox, stored)
    expect(schema.safeParse(values).success).toBe(true)
    const result = schema.safeParse({ ...values, name: ' ', sync_interval_seconds: 5 })
    expect(result.error?.issues.map((i) => [i.path.join('.'), i.message])).toEqual([
      ['name', 'common:validation.required'],
      ['sync_interval_seconds', 'common:validation.tooSmall'],
    ])
  })

  it('makes stored secrets required again once the API URL changes', () => {
    const schema = buildIntegrationSchema(proxmox, integrationContext(stored))
    const values = buildIntegrationDefaults(proxmox, stored)
    values.config.base_url = 'https://attacker.example:8006'
    const result = schema.safeParse(values)
    expect(result.error?.issues.map((i) => [i.path.join('.'), i.message])).toEqual([
      ['secrets.token_secret.value', 'integrations:secret.reenterRequired'],
    ])
    // Reverting the URL restores "leave empty to keep".
    values.config.base_url = 'https://pve:8006'
    expect(schema.safeParse(values).success).toBe(true)
  })

  it('sends the stored secrets again in the PATCH that changes the API URL', () => {
    const values = buildIntegrationDefaults(proxmox, stored)
    values.config.base_url = 'https://pve-new:8006'
    values.secrets.token_secret = { mode: 'keep', value: 'same-or-new-secret' }
    expect(buildUpdateIntegrationRequest(proxmox, stored, values)).toMatchObject({
      config: { base_url: 'https://pve-new:8006' },
      secrets: { token_secret: 'same-or-new-secret' },
    })
    // Same URL: a value left in a kept secret is not sent.
    values.config.base_url = 'https://pve:8006'
    expect(buildUpdateIntegrationRequest(proxmox, stored, values)).not.toHaveProperty('secrets')
  })

  it('puts the 422 "provide again" details under the matching inputs', () => {
    const map = integrationErrorFieldMap(proxmox)
    expect(map['secrets.token_secret']).toBe('secrets.token_secret.value')
    expect(map['config.base_url']).toBe('config.base_url')
  })

  it('maps API errors without letting a generated field steal a fixed one', () => {
    const type: IntegrationType = {
      ...webhook,
      fields: [
        { key: 'name', label: 'Remote name', type: 'string', required: false, secret: false },
      ],
    }
    const map = integrationErrorFieldMap(type)
    expect(map.name).toBeUndefined()
    expect(map['config.name']).toBe('config.name')
  })
})
