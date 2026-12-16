import type { Agent, AgentListParams, EnrollmentToken } from '@/api/types'

/** Connection state shown for an agent (StatusBadge kind "agent"). */
export type AgentConnection = 'online' | 'offline' | 'revoked'

export const CONNECTION_FILTERS: readonly AgentConnection[] = ['online', 'offline', 'revoked']

/** A revoked agent is neither online nor offline: it will never come back. */
export function agentConnection(agent: Pick<Agent, 'status' | 'online'>): AgentConnection {
  if (agent.status === 'revoked') return 'revoked'
  return agent.online ? 'online' : 'offline'
}

/** Parses the `state` URL filter. */
export function parseConnection(value: string | undefined): AgentConnection | null {
  return CONNECTION_FILTERS.find((c) => c === value) ?? null
}

/** API filters of a connection state (`GET /agents?status&online`). */
export function connectionParams(
  connection: AgentConnection | null,
): Pick<AgentListParams, 'status' | 'online'> {
  switch (connection) {
    case 'online':
      return { status: 'active', online: true }
    case 'offline':
      return { status: 'active', online: false }
    case 'revoked':
      return { status: 'revoked' }
    default:
      return {}
  }
}

/** Capabilities with a dedicated badge, in display order. */
export const KNOWN_CAPABILITIES = ['docker', 'proxmox', 'pbs', 'smart', 'zfs'] as const

/** Known capabilities first (fixed order), then any other the agent reports. */
export function sortCapabilities(capabilities: readonly string[]): string[] {
  const known = KNOWN_CAPABILITIES.filter((c) => capabilities.includes(c))
  const other = capabilities.filter((c) => !(KNOWN_CAPABILITIES as readonly string[]).includes(c))
  return [...known, ...[...other].sort()]
}

/** Remaining uses of a token. */
export function remainingUses(token: Pick<EnrollmentToken, 'max_uses' | 'use_count'>): number {
  return Math.max(0, token.max_uses - token.use_count)
}

/** Tokens sorted for display: active first, then newest. */
export function sortTokens(tokens: readonly EnrollmentToken[]): EnrollmentToken[] {
  return [...tokens].sort((a, b) => {
    const active = Number(b.state === 'active') - Number(a.state === 'active')
    return active || b.created_at.localeCompare(a.created_at)
  })
}
