import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import type { Agent } from '@/api/types'
import { ConfirmDialog } from '@/components/ui/ConfirmDialog'
import { notify } from '@/components/ui/toast'

import { useDeleteAgent, useRevokeAgent } from '../api'

/** A destructive action waiting for confirmation. */
export interface DangerAction {
  kind: 'revoke' | 'delete'
  agent: Agent
}

/** Confirmations for revoking and deleting an agent. */
export function AgentDangerDialogs({
  action,
  onClose,
}: {
  action: DangerAction | null
  onClose: () => void
}) {
  const { t } = useTranslation('agents')
  const revoke = useRevokeAgent()
  const remove = useDeleteAgent()
  // Keep the text while the dialog animates out.
  const [shown, setShown] = useState(action)
  if (action && action !== shown) setShown(action)
  const agent = shown?.agent
  const name = agent ? agent.hostname || agent.asset.name : ''
  const kind = shown?.kind ?? 'revoke'

  return (
    <ConfirmDialog
      open={action !== null}
      onOpenChange={(open) => !open && onClose()}
      title={t(`${kind}.title`, { name })}
      description={t(`${kind}.description`, { asset: agent?.asset.name ?? '' })}
      confirmLabel={t(`${kind}.confirm`)}
      confirmationText={kind === 'delete' ? name : undefined}
      onConfirm={async () => {
        if (!agent) return
        if (kind === 'revoke') {
          await revoke.mutateAsync(agent.id)
          notify.success(t('toast.revoked', { name }))
        } else {
          await remove.mutateAsync(agent.id)
          notify.success(t('toast.deleted', { name }))
        }
      }}
    />
  )
}
