import type { Agent, CreateEnrollmentTokenRequest, EnrollmentToken } from '@/api/types'
import { toDate } from '@/lib/format'

import { effectiveMaxUses, type EnrolledAgent, type WizardDraft } from './wizard'

/** `POST /agents/enrollment-tokens` body for the wizard's choices. */
export function buildEnrollmentRequest(draft: WizardDraft): CreateEnrollmentTokenRequest {
  const body: CreateEnrollmentTokenRequest = {
    max_uses: effectiveMaxUses(draft),
    expires_in_hours: draft.expiresInHours,
  }
  const name = draft.name.trim()
  if (name) body.name = name
  switch (draft.mode) {
    case 'new_server':
      body.asset_kind = 'server'
      if (draft.locationId) body.location_id = draft.locationId
      break
    case 'new_vm':
      body.asset_kind = 'vm'
      if (draft.parent) body.parent_asset_id = draft.parent.id
      if (draft.locationId) body.location_id = draft.locationId
      break
    case 'existing':
      if (draft.asset) {
        body.asset_id = draft.asset.id
        body.asset_kind = draft.asset.kind === 'vm' ? 'vm' : 'server'
      }
      break
  }
  return body
}

/** Hosts enrolled with `token` since it was created (its creation count is the baseline). */
export function enrolledCount(
  current: EnrollmentToken | undefined,
  created: EnrollmentToken,
): number {
  if (!current) return 0
  return Math.max(0, current.use_count - created.use_count)
}

/** Clocks of the browser and the server may disagree a little. */
const SKEW_MS = 2 * 60_000

/** Hints from realtime `agent.connection_changed` events. */
export interface EnrollmentHint {
  agentId: string | null
  assetId: string | null
}

/**
 * Finds the agent that enrolled with a token. In order: the agent on the
 * bound asset; the agent a realtime event announced; the newest agent
 * created after the token (newest wins: with several uses, the last one).
 */
export function findEnrolledAgent(
  agents: readonly Agent[],
  token: Pick<EnrollmentToken, 'created_at' | 'asset'>,
  hint: EnrollmentHint | null,
): Agent | null {
  if (token.asset) {
    const bound = agents.find((a) => a.asset.id === token.asset?.id && a.status === 'active')
    if (bound) return bound
  }
  const since = (toDate(token.created_at)?.getTime() ?? 0) - SKEW_MS
  const created = (a: Agent) => toDate(a.created_at)?.getTime() ?? 0
  const recent = agents.filter((a) => a.status === 'active' && created(a) >= since)
  if (hint) {
    const hinted = recent.find((a) => a.id === hint.agentId || a.asset.id === hint.assetId)
    if (hinted) return hinted
  }
  return recent.reduce<Agent | null>(
    (best, a) => (!best || created(a) > created(best) ? a : best),
    null,
  )
}

/** Summary shown by the success step. */
export function toEnrolledAgent(agent: Agent | null, count: number): EnrolledAgent {
  return {
    agentId: agent?.id ?? null,
    assetId: agent?.asset.id ?? null,
    assetName: agent?.asset.name ?? null,
    hostname: agent?.hostname || null,
    count,
  }
}

/**
 * Server URL embedded in an install command: the script URL of
 * `(echo INFRADASH_ENROLL_TOKEN=…; curl -fsSL <server>/install.sh) | sudo bash -s`
 * (the token travels on the script's stdin, never in argv), or of the older
 * `curl -fsSL <server>/install.sh | sudo bash -s -- --token …` form.
 */
export function serverUrlOf(command: string): string | null {
  const match = /(https?:\/\/\S+?)\/install\.sh/.exec(command)
  return match?.[1] ?? null
}
