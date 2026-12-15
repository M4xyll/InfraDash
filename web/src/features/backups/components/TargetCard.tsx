import { Bot, CircleAlert, CircleCheck, ListFilter, PencilLine } from 'lucide-react'
import { createElement, memo } from 'react'
import { useTranslation } from 'react-i18next'

import type { BackupTarget } from '@/api/types'
import { AssetLink } from '@/components/data/AssetLink'
import { TimeAgo } from '@/components/data/TimeAgo'
import { Badge } from '@/components/ui/Badge'
import { Card } from '@/components/ui/Card'
import { CopyButton } from '@/components/ui/CopyButton'
import { cn } from '@/lib/cn'

import { TARGET_TYPE_ICONS } from '../lib/targetTypes'
import { TargetActionsMenu } from './TargetActionsMenu'
import { TargetCapacityBar } from './TargetCapacityBar'

export interface TargetCardProps {
  target: BackupTarget
  canWrite: boolean
  /** Shows this target's jobs in the jobs table. */
  onShowJobs: (target: BackupTarget) => void
  onEdit: (target: BackupTarget) => void
  onAddJob: (target: BackupTarget) => void
  onDelete: (target: BackupTarget) => void
}

/** One backup destination: identity, capacity against its threshold, source and job health. */
export const TargetCard = memo(function TargetCard({
  target,
  canWrite,
  onShowJobs,
  onEdit,
  onAddJob,
  onDelete,
}: TargetCardProps) {
  const { t } = useTranslation('backups')
  const typeLabel = t(`types.${target.type}`)
  const subtitle = target.provider ? `${typeLabel} · ${target.provider}` : typeLabel
  const titleId = `backup-target-${target.id}`

  return (
    <Card
      aria-labelledby={titleId}
      role="group"
      className={cn(target.failed_jobs > 0 && 'border-down/30')}
    >
      <div className="flex items-start gap-3 px-4 pt-4">
        <span className="grid size-9 shrink-0 place-items-center rounded-md border border-line bg-surface-2 text-fg-muted shadow-highlight [&_svg]:size-4">
          {createElement(TARGET_TYPE_ICONS[target.type], { 'aria-hidden': true })}
        </span>
        <div className="min-w-0 flex-1">
          <h3 id={titleId} className="truncate text-md font-semibold text-fg" title={target.name}>
            {target.name}
          </h3>
          <p className="truncate text-xs text-fg-subtle">{subtitle}</p>
        </div>
        {canWrite ? (
          <TargetActionsMenu
            target={target}
            onEdit={onEdit}
            onAddJob={onAddJob}
            onDelete={onDelete}
          />
        ) : null}
      </div>

      <div className="flex flex-1 flex-col gap-4 px-4 pt-3 pb-4">
        {target.endpoint ? (
          <div className="-mx-1 flex min-w-0 items-center gap-1 rounded-md bg-surface-inset py-0.5 pr-0.5 pl-2.5">
            <span
              className="min-w-0 flex-1 truncate font-mono text-[0.75rem] text-fg-muted"
              title={target.endpoint}
            >
              {target.endpoint}
            </span>
            <CopyButton value={target.endpoint} label={t('targets.copyEndpoint')} size="sm" />
          </div>
        ) : null}

        <TargetCapacityBar target={target} />

        <div className="mt-auto flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1 text-xs text-fg-subtle">
          {target.capacity_source === 'agent' ? (
            <>
              <Badge icon={<Bot />} tone="accent">
                {t('capacitySource.agent')}
              </Badge>
              {target.asset ? <AssetLink asset={target.asset} className="min-w-0 text-xs" /> : null}
              {target.mountpoint ? (
                <span className="truncate font-mono text-2xs" title={target.mountpoint}>
                  {target.mountpoint}
                </span>
              ) : null}
            </>
          ) : (
            <Badge icon={<PencilLine />}>{t('capacitySource.manual')}</Badge>
          )}
          {target.capacity_updated_at ? (
            <span className="ml-auto">
              {t('targets.updated')} <TimeAgo date={target.capacity_updated_at} />
            </span>
          ) : null}
        </div>
      </div>

      <div className="flex items-center justify-between gap-2 border-t border-line-subtle bg-surface-2/40 px-4 py-2">
        <button
          type="button"
          onClick={() => onShowJobs(target)}
          disabled={target.jobs_count === 0}
          className="inline-flex items-center gap-1.5 rounded-xs text-xs font-medium text-fg-muted transition-colors enabled:hover:text-accent-ink disabled:cursor-default disabled:text-fg-subtle"
        >
          <ListFilter aria-hidden className="size-3.5" />
          {t('targets.jobs', { count: target.jobs_count })}
        </button>
        {target.jobs_count === 0 ? null : target.failed_jobs > 0 ? (
          <Badge tone="down" icon={<CircleAlert />}>
            {t('targets.failed', { count: target.failed_jobs })}
          </Badge>
        ) : (
          <Badge tone="up" icon={<CircleCheck />}>
            {t('targets.healthy')}
          </Badge>
        )}
      </div>
    </Card>
  )
})
