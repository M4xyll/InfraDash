import { MoreHorizontal, Pencil, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import type { StoragePool } from '@/api/types'
import { Button } from '@/components/ui/Button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/DropdownMenu'
import { IconButton } from '@/components/ui/IconButton'

export interface PoolActionsMenuProps {
  pool: StoragePool
  onEdit: (pool: StoragePool) => void
  onDelete: (pool: StoragePool) => void
  variant?: 'icon' | 'button'
}

/** Edit / delete menu of a pool (render only for storage:write). */
export function PoolActionsMenu({
  pool,
  onEdit,
  onDelete,
  variant = 'icon',
}: PoolActionsMenuProps) {
  const { t } = useTranslation('storage')
  const label = t('pools.actions', { name: pool.name })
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
          // page header already says which pool it acts on.
          <Button icon={<MoreHorizontal />}>{t('pool.more')}</Button>
        )}
      </DropdownMenuTrigger>
      <DropdownMenuContent onClick={(e) => e.stopPropagation()}>
        <DropdownMenuItem icon={<Pencil />} onSelect={() => onEdit(pool)}>
          {t('pools.edit')}
        </DropdownMenuItem>
        <DropdownMenuSeparator />
        <DropdownMenuItem icon={<Trash2 />} tone="danger" onSelect={() => onDelete(pool)}>
          {t('pools.delete')}
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
