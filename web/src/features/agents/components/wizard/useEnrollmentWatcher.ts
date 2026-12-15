import { useQueryClient } from '@tanstack/react-query'
import { useEffect, useEffectEvent, useRef, useState } from 'react'

import { api } from '@/api/client'
import type { Agent, CreateEnrollmentTokenResponse, EnrollmentToken, List } from '@/api/types'
import { useRealtimeEvent } from '@/lib/realtime'

import { agentKeys, useEnrollmentTokens } from '../../api'
import {
  enrolledCount,
  findEnrolledAgent,
  toEnrolledAgent,
  type EnrollmentHint,
} from '../../lib/enrollment'
import type { EnrolledAgent } from '../../lib/wizard'

const POLL_MS = 3_000

export interface EnrollmentWatch {
  /** Latest server view of the token (undefined until the first poll). */
  token: EnrollmentToken | undefined
}

/**
 * Watches a fresh token until an agent enrols with it: polls the token list
 * every 3 s (inactive tokens included, since a used single-use token becomes
 * "exhausted") and refetches at once on realtime agent/asset events. Then it
 * resolves the new agent and calls `onEnrolled` exactly once.
 */
export function useEnrollmentWatcher(
  enrollment: CreateEnrollmentTokenResponse | null,
  active: boolean,
  onEnrolled: (enrolled: EnrolledAgent) => void,
): EnrollmentWatch {
  const queryClient = useQueryClient()
  const watching = active && enrollment !== null
  const tokens = useEnrollmentTokens(true, {
    refetchInterval: watching ? POLL_MS : false,
    enabled: watching,
  })
  const [hint, setHint] = useState<EnrollmentHint | null>(null)
  const resolved = useRef(false)
  const created = enrollment?.token
  const current = created ? tokens.data?.find((t) => t.id === created.id) : undefined
  const count = created ? enrolledCount(current, created) : 0

  const refresh = () =>
    void queryClient.invalidateQueries({ queryKey: [...agentKeys.all, 'enrollment-tokens'] })

  useRealtimeEvent(
    'status',
    (message) => {
      const data = message.data as { agent_id?: string; asset_id?: string; online?: boolean }
      if (data.online) setHint({ agentId: data.agent_id ?? null, assetId: data.asset_id ?? null })
      refresh()
    },
    { event: 'agent.connection_changed', enabled: watching },
  )
  useRealtimeEvent('inventory', refresh, { event: 'asset.created', enabled: watching })

  const resolve = useEffectEvent(async (token: EnrollmentToken, uses: number) => {
    let agent: Agent | null = null
    try {
      if (hint?.agentId) {
        agent = await queryClient.fetchQuery({
          queryKey: [...agentKeys.all, 'detail', hint.agentId],
          queryFn: ({ signal }) => api.get<Agent>(`/agents/${hint.agentId}`, { signal }),
        })
      } else {
        const list = await queryClient.fetchQuery({
          queryKey: agentKeys.list({ limit: 500 }),
          queryFn: ({ signal }) =>
            api.get<List<Agent>>('/agents', { params: { limit: 500 }, signal }),
          staleTime: 0,
        })
        agent = findEnrolledAgent(list.items, token, hint)
      }
    } catch {
      // The enrolment itself succeeded: show success even if the lookup failed.
    }
    onEnrolled(toEnrolledAgent(agent, uses))
    void queryClient.invalidateQueries({ queryKey: agentKeys.all })
  })

  useEffect(() => {
    if (!watching || !created || count === 0 || resolved.current) return
    resolved.current = true
    void resolve(created, count)
  }, [watching, created, count])

  return { token: current }
}
