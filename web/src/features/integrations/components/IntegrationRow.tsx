import { Ellipsis, Eye, Pencil, PlugZap, RefreshCw, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import type { Integration, IntegrationType } from '@/api/types'
import { StatusBadge } from '@/components/data/StatusBadge'
import { TimeAgo } from '@/components/data/TimeAgo'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/DropdownMenu'
import { IconButton } from '@/components/ui/IconButton'
import { Switch } from '@/components/ui/Switch'
import { formatDuration } from '@/lib/format'

import type { CheckKind } from './IntegrationCheckDialog'
import { IntegrationTypeIcon } from './IntegrationTypeIcon'
import { LastError } from './LastError'

export interface IntegrationRowProps {
  integration: Integration
  /** Localised type, or undefined when the server no longer knows it. */
  type: IntegrationType | undefined
  canWrite: boolean
  onOpen: (integration: Integration) => void
  onToggle: (integration: Integration, enabled: boolean) => void
  onCheck: (integration: Integration, kind: CheckKind) => void
  onDelete: (integration: Integration) => void
}

/** One configured integration: status, last sync, enabled switch and actions. */
export function IntegrationRow({
  integration,
  type,
  canWrite,
  onOpen,
  onToggle,
  onCheck,
  onDelete,
}: IntegrationRowProps) {
  const { t } = useTranslation('integrations')
  const status = integration.enabled ? integration.status : 'disabled'
  const syncs = type?.supports_sync ?? false
  return (
    <li className="flex flex-col gap-2.5 px-4 py-3.5 transition-colors hover:bg-surface-2/40">
      <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
        <div className="flex min-w-0 flex-1 basis-60 items-center gap-3">
          <IntegrationTypeIcon type={type ?? { type: integration.type, category: 'ddos' }} />
          <div className="flex min-w-0 flex-col">
            <button
              type="button"
              onClick={() => onOpen(integration)}
              className="truncate rounded-xs text-left text-sm font-semibold text-fg underline-offset-2 hover:text-accent-ink hover:underline"
            >
              {integration.name}
            </button>
            <span className="truncate text-xs text-fg-subtle">
              {type?.name ?? integration.type}
            </span>
          </div>
        </div>

        <div className="flex min-w-0 flex-wrap items-center gap-x-5 gap-y-1.5 text-xs text-fg-subtle">
          <StatusBadge kind="integration" status={status} />
          {syncs ? (
            <span className="flex items-center gap-1.5">
              <RefreshCw className="size-3.5" aria-hidden />
              <span>
                {t('list.lastSync')}{' '}
                <TimeAgo
                  date={integration.last_sync_at}
                  fallback={t('list.neverSynced')}
                  className="text-fg-muted"
                />
              </span>
              <span aria-hidden className="text-fg-faint">
                ·
              </span>
              <span className="numeric">
                {t('list.every', { every: formatDuration(integration.sync_interval_seconds) })}
              </span>
            </span>
          ) : null}
        </div>

        <div className="ml-auto flex shrink-0 items-center gap-2">
          <Switch
            size="sm"
            checked={integration.enabled}
            disabled={!canWrite}
            onCheckedChange={(checked) => onToggle(integration, checked)}
            aria-label={t('list.enabledLabel', { name: integration.name })}
          />
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <IconButton
                size="sm"
                icon={<Ellipsis />}
                label={t('list.actions', { name: integration.name })}
                tooltip={false}
              />
            </DropdownMenuTrigger>
            <DropdownMenuContent>
              <DropdownMenuItem
                icon={canWrite ? <Pencil /> : <Eye />}
                onSelect={() => onOpen(integration)}
              >
                {canWrite ? t('common:actions.edit') : t('actions.view')}
              </DropdownMenuItem>
              {canWrite ? (
                <>
                  <DropdownMenuItem
                    icon={<PlugZap />}
                    onSelect={() => onCheck(integration, 'test')}
                  >
                    {t('actions.test')}
                  </DropdownMenuItem>
                  {syncs ? (
                    <DropdownMenuItem
                      icon={<RefreshCw />}
                      disabled={!integration.enabled}
                      onSelect={() => onCheck(integration, 'sync')}
                    >
                      {t('actions.syncNow')}
                    </DropdownMenuItem>
                  ) : null}
                  <DropdownMenuSeparator />
                  <DropdownMenuItem
                    tone="danger"
                    icon={<Trash2 />}
                    onSelect={() => onDelete(integration)}
                  >
                    {t('common:actions.delete')}
                  </DropdownMenuItem>
                </>
              ) : null}
            </DropdownMenuContent>
          </DropdownMenu>
        </div>
      </div>
      {integration.last_error && integration.enabled ? (
        <LastError error={integration.last_error} className="sm:ml-12" />
      ) : null}
    </li>
  )
}
