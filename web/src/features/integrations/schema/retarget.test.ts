import { describe, expect, it } from 'vitest'

import { credentialRetarget, isCredentialTarget } from './retarget'
import type { SchemaContext, SchemaField } from './types'

const f = (over: Partial<SchemaField> & Pick<SchemaField, 'key' | 'type'>): SchemaField => ({
  label: over.key,
  required: false,
  secret: false,
  ...over,
})

/** Proxmox-like type: one URL target, one secret, other non-secret settings. */
const fields: SchemaField[] = [
  f({ key: 'base_url', type: 'url', required: true }),
  f({ key: 'token_id', type: 'string', required: true }),
  f({ key: 'token_secret', type: 'password', required: true, secret: true }),
  f({ key: 'headers', type: 'textarea', secret: true }),
  f({ key: 'verify_tls', type: 'boolean' }),
]

const storedConfig = { base_url: 'https://pve:8006', token_id: 'a@pve!b', verify_tls: true }

const edit = (
  configuredSecrets: string[],
  config: Record<string, unknown> = storedConfig,
): SchemaContext => ({
  mode: 'edit',
  configuredSecrets,
  storedConfig: config,
})

const values = (over: Record<string, string | boolean | null> = {}) => ({
  base_url: 'https://pve:8006',
  token_id: 'a@pve!b',
  verify_tls: true,
  ...over,
})

describe('isCredentialTarget', () => {
  it('is every non-secret url field', () => {
    expect(isCredentialTarget({ type: 'url', secret: false })).toBe(true)
    expect(isCredentialTarget({ type: 'string', secret: false })).toBe(false)
    // A secret URL (a notification webhook) is itself a secret, not a target.
    expect(isCredentialTarget({ type: 'url', secret: true })).toBe(false)
  })
})

describe('credentialRetarget', () => {
  it('asks for every stored secret again when the URL changes', () => {
    const ctx = edit(['token_secret', 'headers'])
    expect(credentialRetarget(fields, ctx, values({ base_url: 'https://evil:8006' }))).toEqual({
      changed: ['base_url'],
      secrets: ['token_secret', 'headers'],
    })
  })

  it('asks for nothing while the URL is unchanged', () => {
    const ctx = edit(['token_secret'])
    expect(credentialRetarget(fields, ctx, values()).secrets).toEqual([])
    // The server trims text: surrounding spaces are not a change.
    expect(
      credentialRetarget(fields, ctx, values({ base_url: ' https://pve:8006 ' })).secrets,
    ).toEqual([])
  })

  it('lifts the requirement when the URL is reverted', () => {
    const ctx = edit(['token_secret'])
    const edited = values({ base_url: 'https://other:8006' })
    expect(credentialRetarget(fields, ctx, edited).secrets).toEqual(['token_secret'])
    edited.base_url = 'https://pve:8006'
    expect(credentialRetarget(fields, ctx, edited)).toEqual({ changed: [], secrets: [] })
  })

  it('has nothing to ask without stored secrets', () => {
    expect(
      credentialRetarget(fields, edit([]), values({ base_url: 'https://other:8006' })),
    ).toEqual({ changed: ['base_url'], secrets: [] })
  })

  it('ignores changes to fields that are not credential targets', () => {
    const ctx = edit(['token_secret'])
    expect(
      credentialRetarget(fields, ctx, values({ token_id: 'c@pve!d', verify_tls: false })),
    ).toEqual({ changed: [], secrets: [] })
  })

  it('treats a missing stored value like an empty one', () => {
    const ctx = edit(['token_secret'], { token_id: 'a@pve!b' })
    expect(credentialRetarget(fields, ctx, values({ base_url: '' })).secrets).toEqual([])
    expect(credentialRetarget(fields, ctx, values({ base_url: null })).secrets).toEqual([])
    expect(credentialRetarget(fields, ctx, values()).secrets).toEqual(['token_secret'])
  })

  it('only lists stored secrets of this type', () => {
    const ctx = edit(['token_secret', 'gone'])
    expect(
      credentialRetarget(fields, ctx, values({ base_url: 'https://other:8006' })).secrets,
    ).toEqual(['token_secret'])
  })

  it('does not apply on create or without a stored config (notification channels)', () => {
    const changed = values({ base_url: 'https://other:8006' })
    expect(
      credentialRetarget(fields, { mode: 'create', configuredSecrets: [] }, changed).secrets,
    ).toEqual([])
    expect(
      credentialRetarget(fields, { mode: 'edit', configuredSecrets: ['token_secret'] }, changed)
        .secrets,
    ).toEqual([])
  })
})
