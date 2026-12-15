import { usePermission } from '@/lib/hooks/usePermission'
import { PERMISSIONS } from '@/lib/permissions'

/** A first-step shortcut of the dashboard. */
export interface QuickAction {
  key: 'addServer' | 'enrollAgent' | 'createSubnet'
  /** Create dialogs open from `?create=1`. */
  to: string
}

/** The shortcuts the caller is allowed to use, in display order. */
export function useQuickActions(): QuickAction[] {
  const canAddServer = usePermission(PERMISSIONS.assetsWrite)
  const canEnroll = usePermission(PERMISSIONS.agentsWrite)
  const canCreateSubnet = usePermission(PERMISSIONS.ipamWrite)
  const actions: QuickAction[] = []
  if (canAddServer) actions.push({ key: 'addServer', to: '/servers?create=1' })
  if (canEnroll) actions.push({ key: 'enrollAgent', to: '/agents?create=1' })
  if (canCreateSubnet) actions.push({ key: 'createSubnet', to: '/ipam?create=1' })
  return actions
}
