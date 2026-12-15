import { ListPlus, MoreHorizontal, Pencil, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import type { BackupTarget } from '@/api/types'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/DropdownMenu'
import { IconButton } from '@/components/ui/IconButton'

export interface TargetActionsMenuProps {
  target: BackupTarget
  onEdit: (target: BackupTarget) => void
  onAddJob: (target: BackupTarget) => void
  onDelete: (target: BackupTarget) => void
}

/** Edit / add job / delete menu of a target card (render only for storage:write). */
export function TargetActionsMenu({ target, onEdit, onAddJob, onDelete }: TargetActionsMenuProps) {
  const { t } = useTranslation('backups')
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <IconButton
          label={t('targets.actions', { name: target.name })}
          icon={<MoreHorizontal />}
          size="sm"
          variant="ghost"
          tooltip={false}
        />
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end">
        <DropdownMenuItem icon={<Pencil />} onSelect={() => onEdit(target)}>
          {t('targets.edit')}
        </DropdownMenuItem>
        <DropdownMenuItem icon={<ListPlus />} onSelect={() => onAddJob(target)}>
          {t('targets.addJob')}
        </DropdownMenuItem>
        <DropdownMenuSeparator />
        <DropdownMenuItem icon={<Trash2 />} tone="danger" onSelect={() => onDelete(target)}>
          {t('targets.delete')}
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
