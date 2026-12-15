import { Ban, Ellipsis, ExternalLink, Pencil, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { useNavigate } from 'react-router'

import type { Agent } from '@/api/types'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/DropdownMenu'
import { IconButton } from '@/components/ui/IconButton'

export interface AgentRowActionsProps {
  agent: Agent
  canWrite: boolean
  onEdit: (agent: Agent) => void
  onRevoke: (agent: Agent) => void
  onDelete: (agent: Agent) => void
}

/** Row menu: open asset, settings, revoke, delete. */
export function AgentRowActions({
  agent,
  canWrite,
  onEdit,
  onRevoke,
  onDelete,
}: AgentRowActionsProps) {
  const { t } = useTranslation('agents')
  const navigate = useNavigate()
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <IconButton
          size="sm"
          icon={<Ellipsis />}
          label={t('table.actionsFor', { name: agent.hostname || agent.asset.name })}
          tooltip={false}
        />
      </DropdownMenuTrigger>
      <DropdownMenuContent>
        <DropdownMenuItem
          icon={<ExternalLink />}
          onSelect={() => void navigate(`/assets/${agent.asset.id}`)}
        >
          {t('actions.openAsset')}
        </DropdownMenuItem>
        {canWrite ? (
          <>
            <DropdownMenuItem icon={<Pencil />} onSelect={() => onEdit(agent)}>
              {t('actions.settings')}
            </DropdownMenuItem>
            <DropdownMenuSeparator />
            {agent.status === 'active' ? (
              <DropdownMenuItem tone="danger" icon={<Ban />} onSelect={() => onRevoke(agent)}>
                {t('actions.revoke')}
              </DropdownMenuItem>
            ) : null}
            <DropdownMenuItem tone="danger" icon={<Trash2 />} onSelect={() => onDelete(agent)}>
              {t('common:actions.delete')}
            </DropdownMenuItem>
          </>
        ) : null}
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
