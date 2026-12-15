import { MoreHorizontal, Pause, Pencil, Play, Terminal, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import type { BackupJob } from '@/api/types'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/DropdownMenu'
import { IconButton } from '@/components/ui/IconButton'

export interface JobActionsMenuProps {
  job: BackupJob
  canWrite: boolean
  onEdit: (job: BackupJob) => void
  onReport: (job: BackupJob) => void
  onToggle: (job: BackupJob) => void
  onDelete: (job: BackupJob) => void
}

/** Row menu of a job. The script helper is read-only, so everyone sees it. */
export function JobActionsMenu({
  job,
  canWrite,
  onEdit,
  onReport,
  onToggle,
  onDelete,
}: JobActionsMenuProps) {
  const { t } = useTranslation('backups')
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <IconButton
          label={t('jobs.actions', { name: job.name })}
          icon={<MoreHorizontal />}
          size="sm"
          tooltip={false}
          onClick={(e) => e.stopPropagation()}
        />
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" onClick={(e) => e.stopPropagation()}>
        {canWrite ? (
          <DropdownMenuItem icon={<Pencil />} onSelect={() => onEdit(job)}>
            {t('jobs.edit')}
          </DropdownMenuItem>
        ) : null}
        <DropdownMenuItem icon={<Terminal />} onSelect={() => onReport(job)}>
          {t('jobs.report')}
        </DropdownMenuItem>
        {canWrite ? (
          <>
            <DropdownMenuItem
              icon={job.enabled ? <Pause /> : <Play />}
              onSelect={() => onToggle(job)}
            >
              {job.enabled ? t('jobs.pause') : t('jobs.resume')}
            </DropdownMenuItem>
            <DropdownMenuSeparator />
            <DropdownMenuItem icon={<Trash2 />} tone="danger" onSelect={() => onDelete(job)}>
              {t('jobs.delete')}
            </DropdownMenuItem>
          </>
        ) : null}
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
