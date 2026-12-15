import { describe, expect, it } from 'vitest'

import type { IntegrationType } from '@/api/types'

import { detailEntries, humanizeKey } from './details'
import { countByType, groupByCategory, typeVisual } from './catalog'
import { localizeType } from './fieldText'
import { buildWebhookSnippet, shellQuote } from './webhookSnippet'

const type = (id: string, category: string): IntegrationType => ({
  type: id,
  category: category as IntegrationType['category'],
  name: id,
  description: '',
  fields: [],
  supports_sync: false,
  supports_webhook: false,
})

describe('groupByCategory', () => {
  it('puts hypervisors first, then anti-DDoS, then unknown categories', () => {
    const groups = groupByCategory([
      type('ddos_ovh', 'ddos'),
      type('backup_x', 'backup'),
      type('proxmox', 'hypervisor'),
      type('ddos_webhook', 'ddos'),
    ])
    expect(groups.map((g) => g.category)).toEqual(['hypervisor', 'ddos', 'backup'])
    expect(groups[1]?.types.map((t) => t.type)).toEqual(['ddos_ovh', 'ddos_webhook'])
  })
})

describe('countByType', () => {
  it('counts configured integrations per type', () => {
    expect(
      countByType([{ type: 'proxmox' }, { type: 'proxmox' }, { type: 'ddos_ovh' }] as never),
    ).toEqual({
      proxmox: 2,
      ddos_ovh: 1,
    })
  })
})

describe('typeVisual', () => {
  it('derives an icon family from the type id', () => {
    expect(typeVisual(type('proxmox', 'hypervisor'))).toBe('proxmox')
    expect(typeVisual(type('ddos_webhook', 'ddos'))).toBe('webhook')
    expect(typeVisual(type('ddos_generic_http', 'ddos'))).toBe('http')
    expect(typeVisual(type('xen', 'hypervisor'))).toBe('hypervisor')
    expect(typeVisual(type('ddos_acme', 'ddos'))).toBe('ddos')
  })
})

describe('localizeType', () => {
  it('translates known keys and keeps server text otherwise', () => {
    const dict: Record<string, string> = {
      'integrations:types.proxmox.name': 'Proxmox VE (fr)',
      'integrations:types.proxmox.fields.base_url.label': "URL de l'API",
      'integrations:types.proxmox.fields.base_url.help': 'Aide',
    }
    const localized = localizeType(
      {
        ...type('proxmox', 'hypervisor'),
        description: 'Server description',
        fields: [
          { key: 'base_url', label: 'API URL', type: 'url', required: true, secret: false },
          {
            key: 'extra',
            label: 'Extra',
            type: 'string',
            required: false,
            secret: false,
            help: 'h',
          },
        ],
      },
      (key) => dict[key],
    )
    expect(localized.name).toBe('Proxmox VE (fr)')
    expect(localized.description).toBe('Server description')
    expect(localized.fields[0]).toMatchObject({ label: "URL de l'API", help: 'Aide' })
    expect(localized.fields[1]).toMatchObject({ label: 'Extra', help: 'h' })
    expect(localized.fields[1]).not.toHaveProperty('placeholder')
  })
})

describe('webhook snippet', () => {
  it('quotes values for the shell', () => {
    expect(shellQuote("it's")).toBe(`'it'\\''s'`)
  })

  it('signs timestamp + "." + body and sends both headers', () => {
    const snippet = buildWebhookSnippet({
      url: 'https://dash.example.com/api/hooks/ddos/42',
      secretPlaceholder: 'SECRET',
    })
    expect(snippet).toContain(`URL='https://dash.example.com/api/hooks/ddos/42'`)
    expect(snippet).toContain(`printf '%s.%s' "$TS" "$BODY" | openssl dgst -sha256 -hmac "$SECRET"`)
    expect(snippet).toContain('X-InfraDash-Timestamp: $TS')
    expect(snippet).toContain('X-InfraDash-Signature: sha256=$SIG')
    expect(snippet).toContain(`SECRET='SECRET'`)
  })
})

describe('detailEntries', () => {
  it('humanises keys and prints values', () => {
    expect(humanizeKey('nodes_found')).toBe('Nodes found')
    expect(
      detailEntries({ nodes_found: 3, version: '8.2', nodes: ['pve1', 'pve2'], raw: { a: 1 } }),
    ).toEqual([
      ['Nodes found', { text: '3', mono: true }],
      ['Version', { text: '8.2', mono: false }],
      ['Nodes', { text: 'pve1, pve2', mono: true }],
      ['Raw', { text: '{"a":1}', mono: true }],
    ])
    expect(detailEntries(undefined)).toEqual([])
  })
})
