import {
  Bot,
  Copy,
  ExternalLink,
  Eye,
  EyeOff,
  MoreHorizontal,
  Pencil,
  Trash2,
  Wrench,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'

import type { AssetDetail } from '@/api/types'
import { Button } from '@/components/ui/Button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/DropdownMenu'
import { IconButton } from '@/components/ui/IconButton'
import { notify } from '@/components/ui/toast'
import { useCopyToClipboard } from '@/lib/hooks/useCopyToClipboard'
import { usePermission } from '@/lib/hooks/usePermission'
import { PERMISSIONS } from '@/lib/permissions'

import { useSetMaintenance, useSetMonitoring } from '../../api'
import { safeManagementUrl } from '../../lib/format'
import { canHaveAgent } from '../../lib/kinds'

export interface AssetActionsProps {
  asset: AssetDetail
  onEdit: () => void
  onDelete: () => void
  onInstallAgent: () => void
}

/** Header actions of the asset page, each gated by its permission. */
export function AssetActions({ asset, onEdit, onDelete, onInstallAgent }: AssetActionsProps) {
  const { t } = useTranslation('inventory')
  const canWrite = usePermission(PERMISSIONS.assetsWrite)
  const canEnroll = usePermission(PERMISSIONS.agentsWrite)
  const maintenance = useSetMaintenance()
  const monitoring = useSetMonitoring()
  const { copy } = useCopyToClipboard()
  const url = safeManagementUrl(asset.management_url)
  const offerAgent = canEnroll && canHaveAgent(asset.kind) && !asset.agent

  const toggleMaintenance = () => {
    const next = !asset.maintenance
    maintenance.mutate(
      { id: asset.id, maintenance: next },
      {
        onSuccess: () =>
          notify.success(
            t(next ? 'toast.maintenanceOn' : 'toast.maintenanceOff', { name: asset.name }),
          ),
      },
    )
  }

  const toggleMonitoring = () => {
    const next = !asset.monitoring
    monitoring.mutate(
      { id: asset.id, monitoring: next },
      {
        onSuccess: () =>
          notify.success(
            t(next ? 'toast.monitoringOn' : 'toast.monitoringOff', { name: asset.name }),
          ),
      },
    )
  }

  return (
    <>
      {url ? (
        <Button asChild variant="outline">
          <a href={url} target="_blank" rel="noopener noreferrer">
            <ExternalLink aria-hidden />
            {t('actions.openManagement')}
          </a>
        </Button>
      ) : null}
      {offerAgent ? (
        <Button icon={<Bot />} onClick={onInstallAgent}>
          {t('actions.installAgent')}
        </Button>
      ) : null}
      {canWrite ? (
        <Button
          icon={<Wrench />}
          onClick={toggleMaintenance}
          loading={maintenance.isPending}
          aria-pressed={asset.maintenance}
        >
          {asset.maintenance ? t('actions.endMaintenance') : t('actions.startMaintenance')}
        </Button>
      ) : null}
      <DropdownMenu>
        <DropdownMenuTrigger asChild>
          <IconButton variant="secondary" icon={<MoreHorizontal />} label={t('actions.more')} />
        </DropdownMenuTrigger>
        <DropdownMenuContent>
          <DropdownMenuItem
            icon={<Copy />}
            onSelect={() => {
              void copy(asset.id).then((ok) => {
                if (ok) notify.success(t('common:feedback.copied'))
              })
            }}
          >
            {t('actions.copyId')}
          </DropdownMenuItem>
          {canWrite ? (
            <>
              <DropdownMenuItem
                icon={asset.monitoring ? <EyeOff /> : <Eye />}
                onSelect={toggleMonitoring}
              >
                {asset.monitoring ? t('actions.disableMonitoring') : t('actions.enableMonitoring')}
              </DropdownMenuItem>
              <DropdownMenuSeparator />
              <DropdownMenuItem icon={<Trash2 />} tone="danger" onSelect={onDelete}>
                {t('actions.delete')}
              </DropdownMenuItem>
            </>
          ) : null}
        </DropdownMenuContent>
      </DropdownMenu>
      {canWrite ? (
        <Button variant="primary" icon={<Pencil />} onClick={onEdit}>
          {t('actions.edit')}
        </Button>
      ) : null}
    </>
  )
}
