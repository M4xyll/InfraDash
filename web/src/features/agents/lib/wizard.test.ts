import { describe, expect, it } from 'vitest'

import type { CreateEnrollmentTokenResponse } from '@/api/types'

import {
  canAdvance,
  effectiveMaxUses,
  initialWizardState,
  optionsError,
  stepIndex,
  targetError,
  wizardReducer,
  type WizardAction,
  type WizardState,
} from './wizard'

const enrollment: CreateEnrollmentTokenResponse = {
  token: {
    id: 't1',
    name: '',
    token_prefix: 'ide_abcd',
    asset: null,
    asset_kind: 'server',
    parent_asset: null,
    location: null,
    max_uses: 1,
    use_count: 0,
    expires_at: '2026-12-16T10:00:00Z',
    revoked_at: null,
    created_at: '2026-12-15T10:00:00Z',
    state: 'active',
  },
  secret: 'ide_secret',
  install: {
    command: '(echo INFRADASH_ENROLL_TOKEN=ide_secret; curl …) | sudo bash -s',
    premium_command: '(echo INFRADASH_ENROLL_TOKEN=ide_secret; curl …) | sudo bash -s -- --premium',
    uninstall_command: 'curl … --uninstall',
  },
}

const run = (...actions: WizardAction[]): WizardState =>
  actions.reduce(wizardReducer, initialWizardState())

describe('wizard state machine', () => {
  it('walks target → options → install → waiting → connected', () => {
    let state = run({ type: 'next' })
    expect(state.step).toBe('options')
    state = wizardReducer(state, { type: 'created', enrollment })
    expect(state).toMatchObject({ step: 'install', direction: 1, enrollment })
    state = wizardReducer(state, { type: 'next' })
    expect(state.step).toBe('waiting')
    state = wizardReducer(state, {
      type: 'enrolled',
      enrolled: { agentId: 'a1', assetId: 's1', assetName: 'web-01', hostname: 'web-01', count: 1 },
    })
    expect(state.step).toBe('connected')
    expect(state.enrolled?.assetName).toBe('web-01')
  })

  it('requires a host for a new VM and an asset for an existing machine', () => {
    let state = run({ type: 'update', patch: { mode: 'new_vm' } })
    expect(targetError(state.draft)).toBe('agents:wizard.target.parentRequired')
    expect(canAdvance(state)).toBe(false)
    expect(wizardReducer(state, { type: 'next' }).step).toBe('target')

    state = wizardReducer(state, {
      type: 'update',
      patch: { parent: { id: 'h1', name: 'pve-1', kind: 'server' } },
    })
    expect(wizardReducer(state, { type: 'next' }).step).toBe('options')

    state = wizardReducer(state, { type: 'update', patch: { mode: 'existing' } })
    expect(targetError(state.draft)).toBe('agents:wizard.target.assetRequired')
  })

  it('goes back from options and from waiting, never from install', () => {
    const options = run({ type: 'next' })
    expect(wizardReducer(options, { type: 'back' })).toMatchObject({
      step: 'target',
      direction: -1,
    })

    const install = wizardReducer(options, { type: 'created', enrollment })
    expect(wizardReducer(install, { type: 'back' })).toBe(install)

    const waiting = wizardReducer(install, { type: 'next' })
    expect(wizardReducer(waiting, { type: 'back' }).step).toBe('install')
  })

  it('freezes the draft once the token exists', () => {
    const install = run({ type: 'next' }, { type: 'created', enrollment })
    expect(wizardReducer(install, { type: 'update', patch: { maxUses: 50 } })).toBe(install)
  })

  it('ignores out-of-order events', () => {
    const start = initialWizardState()
    expect(wizardReducer(start, { type: 'created', enrollment })).toBe(start)
    expect(
      wizardReducer(start, {
        type: 'enrolled',
        enrolled: { agentId: null, assetId: null, assetName: null, hostname: null, count: 1 },
      }),
    ).toBe(start)
    const install = run({ type: 'next' }, { type: 'created', enrollment })
    expect(wizardReducer(install, { type: 'created', enrollment })).toBe(install)
  })

  it('jumps straight to success when the agent connects during the install step', () => {
    const install = run({ type: 'next' }, { type: 'created', enrollment })
    const done = wizardReducer(install, {
      type: 'enrolled',
      enrolled: { agentId: 'a', assetId: 'b', assetName: 'c', hostname: 'c', count: 1 },
    })
    expect(done.step).toBe('connected')
  })

  it('resets to a fresh draft', () => {
    const done = run({ type: 'update', patch: { maxUses: 10 } }, { type: 'next' })
    expect(wizardReducer(done, { type: 'reset' })).toEqual(initialWizardState())
  })

  it('validates options ranges', () => {
    const draft = initialWizardState().draft
    expect(optionsError(draft)).toBeNull()
    expect(optionsError({ ...draft, maxUses: 0 })).toBe('agents:wizard.options.maxUsesRange')
    expect(optionsError({ ...draft, maxUses: 1001 })).toBe('agents:wizard.options.maxUsesRange')
    expect(optionsError({ ...draft, expiresInHours: 721 })).toBe(
      'agents:wizard.options.expiryRange',
    )
    expect(optionsError({ ...draft, expiresInHours: 1.5 })).toBe(
      'agents:wizard.options.expiryRange',
    )
  })

  it('allows a single use for a token bound to an existing asset', () => {
    const draft = { ...initialWizardState().draft, maxUses: 50 }
    expect(effectiveMaxUses(draft)).toBe(50)
    expect(effectiveMaxUses({ ...draft, mode: 'existing' })).toBe(1)
    // An invalid mass-deployment value left over from another mode does not block.
    expect(optionsError({ ...draft, mode: 'existing', maxUses: Number.NaN })).toBeNull()
  })

  it('maps steps to the progress indicator', () => {
    expect(stepIndex('target')).toBe(0)
    expect(stepIndex('waiting')).toBe(3)
    expect(stepIndex('connected')).toBe(3)
  })
})
