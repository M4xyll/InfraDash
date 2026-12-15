import { usePublicSettings } from '@/api/hooks/usePublicSettings'
import { useMe } from '@/features/auth/api'

export const DEFAULT_INSTANCE_NAME = 'InfraDash'

/** Instance name from GET /settings/public ("InfraDash" until known / signed out). */
export function useInstanceName(): string {
  const { data: me } = useMe()
  const { data } = usePublicSettings({ enabled: Boolean(me) })
  const name = data?.['instance.name']?.trim()
  return name ? name : DEFAULT_INSTANCE_NAME
}
