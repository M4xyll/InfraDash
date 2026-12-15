import { MoreHorizontal, Pencil, Unlink } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import type { IPAddress } from '@/api/types'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/DropdownMenu'
import { IconButton } from '@/components/ui/IconButton'

export interface AddressActionsMenuProps {
  ip: IPAddress
  onEdit: (ip: IPAddress) => void
  onRelease: (ip: IPAddress) => void
}

/** Edit / release menu of an address row (render only for ipam:write). */
export function AddressActionsMenu({ ip, onEdit, onRelease }: AddressActionsMenuProps) {
  const { t } = useTranslation('ipam')
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <IconButton
          label={t('addresses.actions', { address: ip.address })}
          icon={<MoreHorizontal />}
          size="sm"
          tooltip={false}
          onClick={(e) => e.stopPropagation()}
        />
      </DropdownMenuTrigger>
      <DropdownMenuContent onClick={(e) => e.stopPropagation()}>
        <DropdownMenuItem icon={<Pencil />} onSelect={() => onEdit(ip)}>
          {t('addresses.edit')}
        </DropdownMenuItem>
        <DropdownMenuSeparator />
        <DropdownMenuItem icon={<Unlink />} tone="danger" onSelect={() => onRelease(ip)}>
          {t('addresses.release')}
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
