import type { AssetKind, CreateEnrollmentTokenResponse } from '@/api/types'

/** What the new agent will report as: a new server, a new VM, or an existing asset. */
export type TargetMode = 'new_server' | 'new_vm' | 'existing'

/** An asset chosen in a picker (enough to label it). */
export interface AssetChoice {
  id: string
  name: string
  kind: AssetKind
}

/** Everything the user chooses before the token is created. */
export interface WizardDraft {
  mode: TargetMode
  /** Host server of a new VM. */
  parent: AssetChoice | null
  /** Existing server or VM without an agent. */
  asset: AssetChoice | null
  locationId: string | null
  /** Optional label of the token ("web-01 install"). */
  name: string
  /** 1..1000; above 1 for mass deployment. */
  maxUses: number
  /** 1..720 */
  expiresInHours: number
}

/** Steps in order; `connected` is the success state of the last step. */
export type WizardStep = 'target' | 'options' | 'install' | 'waiting' | 'connected'

/** Steps shown in the progress indicator. */
export const WIZARD_STEPS = ['target', 'options', 'install', 'waiting'] as const

/** The agent that enrolled with the token. */
export interface EnrolledAgent {
  agentId: string | null
  assetId: string | null
  assetName: string | null
  hostname: string | null
  /** Hosts enrolled with this token so far. */
  count: number
}

export interface WizardState {
  step: WizardStep
  /** Slide direction of the last transition (1 forward, -1 back). */
  direction: 1 | -1
  draft: WizardDraft
  /** Token, one-time secret and commands; set once created. */
  enrollment: CreateEnrollmentTokenResponse | null
  enrolled: EnrolledAgent | null
}

export type WizardAction =
  | { type: 'update'; patch: Partial<WizardDraft> }
  | { type: 'next' }
  | { type: 'back' }
  | { type: 'created'; enrollment: CreateEnrollmentTokenResponse }
  | { type: 'enrolled'; enrolled: EnrolledAgent }
  | { type: 'reset' }

export const LIMITS = {
  maxUses: { min: 1, max: 1000 },
  expiresInHours: { min: 1, max: 720 },
} as const

/** Starting point: one new server, one use, valid 24 h (server defaults). */
export function initialWizardState(): WizardState {
  return {
    step: 'target',
    direction: 1,
    draft: {
      mode: 'new_server',
      parent: null,
      asset: null,
      locationId: null,
      name: '',
      maxUses: 1,
      expiresInHours: 24,
    },
    enrollment: null,
    enrolled: null,
  }
}

/** i18n key of what blocks the target step, or null when it is complete. */
export function targetError(draft: WizardDraft): string | null {
  if (draft.mode === 'new_vm' && !draft.parent) return 'agents:wizard.target.parentRequired'
  if (draft.mode === 'existing' && !draft.asset) return 'agents:wizard.target.assetRequired'
  return null
}

/**
 * Uses the token will allow. A token bound to an existing asset can only
 * ever enrol that one machine, so mass deployment does not apply to it.
 */
export function effectiveMaxUses(draft: Pick<WizardDraft, 'mode' | 'maxUses'>): number {
  return draft.mode === 'existing' ? 1 : draft.maxUses
}

/** i18n key of what blocks the options step, or null. */
export function optionsError(draft: WizardDraft): string | null {
  const { expiresInHours } = draft
  const maxUses = effectiveMaxUses(draft)
  if (!Number.isInteger(maxUses) || maxUses < LIMITS.maxUses.min || maxUses > LIMITS.maxUses.max)
    return 'agents:wizard.options.maxUsesRange'
  if (
    !Number.isInteger(expiresInHours) ||
    expiresInHours < LIMITS.expiresInHours.min ||
    expiresInHours > LIMITS.expiresInHours.max
  )
    return 'agents:wizard.options.expiryRange'
  return null
}

/** True when "Next" is allowed from the current step. */
export function canAdvance(state: WizardState): boolean {
  switch (state.step) {
    case 'target':
      return targetError(state.draft) === null
    case 'install':
      return state.enrollment !== null
    default:
      // options → install happens through `created` (after the API call).
      return false
  }
}

/** Index of a step in the progress indicator (`connected` counts as the last). */
export function stepIndex(step: WizardStep): number {
  return step === 'connected' ? WIZARD_STEPS.length - 1 : WIZARD_STEPS.indexOf(step)
}

const forward = (state: WizardState, step: WizardStep): WizardState => ({
  ...state,
  step,
  direction: 1,
})
const backward = (state: WizardState, step: WizardStep): WizardState => ({
  ...state,
  step,
  direction: -1,
})

/**
 * The "Add an agent" flow. Once the token exists the draft is frozen (the
 * command already embeds it) and there is no way back to the options:
 * starting over creates a new token.
 */
export function wizardReducer(state: WizardState, action: WizardAction): WizardState {
  switch (action.type) {
    case 'update':
      if (state.enrollment || (state.step !== 'target' && state.step !== 'options')) return state
      return { ...state, draft: { ...state.draft, ...action.patch } }
    case 'next':
      if (!canAdvance(state)) return state
      return state.step === 'target' ? forward(state, 'options') : forward(state, 'waiting')
    case 'back':
      if (state.step === 'options') return backward(state, 'target')
      if (state.step === 'waiting') return backward(state, 'install')
      return state
    case 'created':
      if (state.step !== 'options' || state.enrollment) return state
      return { ...forward(state, 'install'), enrollment: action.enrollment }
    case 'enrolled':
      if (state.step !== 'install' && state.step !== 'waiting') return state
      return { ...forward(state, 'connected'), enrolled: action.enrolled }
    case 'reset':
      return initialWizardState()
  }
}
