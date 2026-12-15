import { MoreHorizontal, Pencil, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import type { Subnet } from '@/api/types'
import { Button } from '@/components/ui/Button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/DropdownMenu'
import { IconButton } from '@/components/ui/IconButton'

export interface SubnetActionsMenuProps {
  subnet: Subnet
  onEdit: (subnet: Subnet) => void
  onDelete: (subnet: Subnet) => void
  /** 'icon' in table rows, 'button' in the detail header. */
  variant?: 'icon' | 'button'
}

/** Edit / delete menu of a subnet (render only for ipam:write). */
export function SubnetActionsMenu({
  subnet,
  onEdit,
  onDelete,
  variant = 'icon',
}: SubnetActionsMenuProps) {
  const { t } = useTranslation('ipam')
  const label = t('subnets.actions', { cidr: subnet.cidr })
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        {variant === 'icon' ? (
          <IconButton
            label={label}
            icon={<MoreHorizontal />}
            size="sm"
            tooltip={false}
            onClick={(e) => e.stopPropagation()}
          />
        ) : (
          // The visible "More" is the name (label in name, WCAG 2.5.3): the
          // page header already says which subnet it acts on.
          <Button icon={<MoreHorizontal />}>{t('detail.more')}</Button>
        )}
      </DropdownMenuTrigger>
      <DropdownMenuContent onClick={(e) => e.stopPropagation()}>
        <DropdownMenuItem icon={<Pencil />} onSelect={() => onEdit(subnet)}>
          {t('subnets.edit')}
        </DropdownMenuItem>
        <DropdownMenuSeparator />
        <DropdownMenuItem icon={<Trash2 />} tone="danger" onSelect={() => onDelete(subnet)}>
          {t('subnets.delete')}
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
