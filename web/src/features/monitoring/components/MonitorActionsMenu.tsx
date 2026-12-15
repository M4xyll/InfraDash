import { ChartLine, Ellipsis, Pencil, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { useNavigate } from 'react-router'

import type { Monitor } from '@/api/types'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/DropdownMenu'
import { IconButton } from '@/components/ui/IconButton'

export interface MonitorActionsMenuProps {
  monitor: Monitor
  onEdit: (monitor: Monitor) => void
  onDelete: (monitor: Monitor) => void
  /** Hide "Open details" (already on the detail page). */
  hideOpen?: boolean
}

/** Row / header overflow menu: details, edit, delete. Render only with monitoring:write. */
export function MonitorActionsMenu({
  monitor,
  onEdit,
  onDelete,
  hideOpen,
}: MonitorActionsMenuProps) {
  const { t } = useTranslation('monitoring')
  const navigate = useNavigate()
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <IconButton
          label={t('actions.menuFor', { name: monitor.name })}
          icon={<Ellipsis />}
          size="sm"
          tooltip={false}
          onClick={(e) => e.stopPropagation()}
        />
      </DropdownMenuTrigger>
      <DropdownMenuContent onClick={(e) => e.stopPropagation()}>
        {hideOpen ? null : (
          <DropdownMenuItem
            icon={<ChartLine />}
            onSelect={() => void navigate(`/monitoring/${monitor.id}`)}
          >
            {t('actions.open')}
          </DropdownMenuItem>
        )}
        <DropdownMenuItem icon={<Pencil />} onSelect={() => onEdit(monitor)}>
          {t('actions.edit')}
        </DropdownMenuItem>
        <DropdownMenuSeparator />
        <DropdownMenuItem icon={<Trash2 />} tone="danger" onSelect={() => onDelete(monitor)}>
          {t('actions.delete')}
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
