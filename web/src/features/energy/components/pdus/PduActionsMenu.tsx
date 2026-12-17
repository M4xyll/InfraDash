import { FlaskConical, MoreHorizontal, Pencil, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import type { EnergyPDU } from '@/api/types'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/DropdownMenu'
import { IconButton } from '@/components/ui/IconButton'

export type PduAction = 'edit' | 'test' | 'delete'

/** Edit / test / delete menu of a PDU (render only for energy:write). */
export function PduActionsMenu({
  pdu,
  onAction,
}: {
  pdu: EnergyPDU
  onAction: (action: PduAction, pdu: EnergyPDU) => void
}) {
  const { t } = useTranslation('energy')
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <IconButton
          label={t('pdus.actions', { name: pdu.name })}
          icon={<MoreHorizontal />}
          size="sm"
          tooltip={false}
        />
      </DropdownMenuTrigger>
      <DropdownMenuContent>
        <DropdownMenuItem icon={<Pencil />} onSelect={() => onAction('edit', pdu)}>
          {t('pdus.edit')}
        </DropdownMenuItem>
        <DropdownMenuItem icon={<FlaskConical />} onSelect={() => onAction('test', pdu)}>
          {t('pdus.test')}
        </DropdownMenuItem>
        <DropdownMenuSeparator />
        <DropdownMenuItem icon={<Trash2 />} tone="danger" onSelect={() => onAction('delete', pdu)}>
          {t('pdus.delete')}
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
