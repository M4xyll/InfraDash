import { MoreHorizontal, Pencil, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import type { Location } from '@/api/types'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '@/components/ui/DropdownMenu'
import { IconButton } from '@/components/ui/IconButton'

/** Edit / delete menu of a location (shown to assets:write only). */
export function LocationMenu({
  location,
  onEdit,
  onDelete,
}: {
  location: Location
  onEdit: (location: Location) => void
  onDelete: (location: Location) => void
}) {
  const { t } = useTranslation('inventory')
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <IconButton
          size="sm"
          icon={<MoreHorizontal />}
          label={t('locations.actionsFor', { name: location.name })}
          tooltip={false}
          onClick={(e) => e.stopPropagation()}
        />
      </DropdownMenuTrigger>
      <DropdownMenuContent onClick={(e) => e.stopPropagation()}>
        <DropdownMenuItem icon={<Pencil />} onSelect={() => onEdit(location)}>
          {t('common:actions.edit')}
        </DropdownMenuItem>
        <DropdownMenuItem icon={<Trash2 />} tone="danger" onSelect={() => onDelete(location)}>
          {t('common:actions.delete')}
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
