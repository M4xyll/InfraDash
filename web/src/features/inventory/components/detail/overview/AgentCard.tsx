import { Bot, Download } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'

import type { Asset } from '@/api/types'
import { KeyValueGrid } from '@/components/data/KeyValueGrid'
import { StatusBadge } from '@/components/data/StatusBadge'
import { TimeAgo } from '@/components/data/TimeAgo'
import { Button } from '@/components/ui/Button'
import { Card, CardBody, CardHeader } from '@/components/ui/Card'
import { usePermission } from '@/lib/hooks/usePermission'
import { PERMISSIONS } from '@/lib/permissions'

import { agentState } from '../../../lib/format'

/** The InfraDash agent reporting for this asset, or how to install one. */
export function AgentCard({
  asset,
  onInstallAgent,
}: {
  asset: Pick<Asset, 'agent'>
  onInstallAgent?: () => void
}) {
  const { t } = useTranslation('inventory')
  const canReadAgents = usePermission(PERMISSIONS.agentsRead)
  const agent = asset.agent
  const state = agentState(asset)
  return (
    <Card>
      <CardHeader
        icon={<Bot />}
        title={t('overview.agent.title')}
        actions={state === 'none' ? null : <StatusBadge kind="agent" status={state} />}
      />
      <CardBody>
        {agent ? (
          <div className="flex flex-col gap-3">
            <KeyValueGrid
              items={[
                { label: t('overview.agent.version'), value: agent.version, mono: true },
                {
                  label: t('overview.agent.lastSeen'),
                  value: <TimeAgo date={agent.last_seen_at} fallback={t('common:state.never')} />,
                },
              ]}
            />
            {canReadAgents ? (
              <Link
                to={`/agents?q=${encodeURIComponent(agent.id)}`}
                className="self-start text-xs text-fg-subtle underline-offset-2 hover:text-fg hover:underline"
              >
                {t('overview.agent.manage')}
              </Link>
            ) : null}
          </div>
        ) : (
          <div className="flex flex-col items-start gap-3">
            <p className="text-sm text-fg-subtle">{t('overview.agent.none')}</p>
            {onInstallAgent ? (
              <Button size="sm" icon={<Download />} onClick={onInstallAgent}>
                {t('actions.installAgent')}
              </Button>
            ) : null}
          </div>
        )}
      </CardBody>
    </Card>
  )
}
