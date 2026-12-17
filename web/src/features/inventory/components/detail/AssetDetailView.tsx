import { useMemo, useState } from 'react'

import type { AssetDetail } from '@/api/types'
import { usePermission, usePermissions } from '@/lib/hooks/usePermission'
import { PERMISSIONS } from '@/lib/permissions'
import { parseTimeRange } from '@/lib/timeRange'
import { useFeatures } from '@/lib/hooks/useFeatures'

import { useUrlParam } from '../../hooks/useUrlParam'
import { parseTab, visibleTabs } from '../../lib/detailTabs'
import { canHaveAgent } from '../../lib/kinds'
import { AssetFormSheet } from '../form/AssetFormSheet'

import { AssetActions } from './AssetActions'
import { AssetHeader } from './AssetHeader'
import { AssetTabs } from './AssetTabs'
import { DeleteAssetDialog } from './DeleteAssetDialog'
import { InstallAgentDialog } from './InstallAgentDialog'

/** Loaded asset page: header with actions, tabs and the dialogs they open. */
export function AssetDetailView({ asset }: { asset: AssetDetail }) {
  const granted = usePermissions()
  const canWrite = usePermission(PERMISSIONS.assetsWrite)
  const canEnroll = usePermission(PERMISSIONS.agentsWrite)
  const { enabled: featureEnabled } = useFeatures()
  const tabs = useMemo(
    () => visibleTabs(asset.kind, granted, featureEnabled),
    [asset.kind, granted, featureEnabled],
  )
  const [tab, setTab] = useUrlParam('tab', (raw) => parseTab(raw, tabs), 'overview')
  const [range, setRange] = useUrlParam('range', (raw) => parseTimeRange(raw, '24h'), '24h')
  const [editOpen, setEditOpen] = useState(false)
  const [deleteOpen, setDeleteOpen] = useState(false)
  const [agentOpen, setAgentOpen] = useState(false)

  const agentKind = canHaveAgent(asset.kind) ? asset.kind : null
  const offerAgent = canEnroll && agentKind !== null && !asset.agent
  const openAgent = offerAgent ? () => setAgentOpen(true) : undefined

  return (
    <>
      <AssetHeader
        asset={asset}
        actions={
          <AssetActions
            asset={asset}
            onEdit={() => setEditOpen(true)}
            onDelete={() => setDeleteOpen(true)}
            onInstallAgent={() => setAgentOpen(true)}
          />
        }
      />
      <AssetTabs
        asset={asset}
        tabs={tabs}
        tab={tab}
        onTabChange={setTab}
        range={range}
        onRangeChange={setRange}
        onInstallAgent={openAgent}
      />
      {canWrite ? (
        <>
          <AssetFormSheet
            open={editOpen}
            onOpenChange={setEditOpen}
            mode={{ type: 'edit', asset }}
          />
          <DeleteAssetDialog asset={asset} open={deleteOpen} onOpenChange={setDeleteOpen} />
        </>
      ) : null}
      {offerAgent && agentKind ? (
        <InstallAgentDialog
          asset={{ id: asset.id, name: asset.name, kind: agentKind }}
          open={agentOpen}
          onOpenChange={setAgentOpen}
        />
      ) : null}
    </>
  )
}
