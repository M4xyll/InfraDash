import { useTranslation } from 'react-i18next'

import type { Subnet } from '@/api/types'
import { ConfirmDialog } from '@/components/ui/ConfirmDialog'
import { notify } from '@/components/ui/toast'

import { useDeleteSubnet } from '../api'
import { usedCount } from '../lib/usage'

export interface DeleteSubnetDialogProps {
  subnet: Subnet | null
  open: boolean
  onOpenChange: (open: boolean) => void
  onDeleted?: () => void
}

/**
 * Typed confirmation before deleting a subnet: its address records go with
 * it, so a misclick must not wipe an address plan.
 */
export function DeleteSubnetDialog({
  subnet,
  open,
  onOpenChange,
  onDeleted,
}: DeleteSubnetDialogProps) {
  const { t } = useTranslation('ipam')
  const remove = useDeleteSubnet()
  const recorded = subnet ? Number(usedCount(subnet.usage)) : 0
  return (
    <ConfirmDialog
      open={open}
      onOpenChange={onOpenChange}
      title={t('deleteSubnet.title', { cidr: subnet?.cidr ?? '' })}
      description={
        recorded > 0
          ? t('deleteSubnet.description', { count: recorded })
          : t('deleteSubnet.descriptionEmpty')
      }
      confirmLabel={t('deleteSubnet.confirm')}
      confirmationText={subnet && recorded > 0 ? subnet.cidr : undefined}
      onConfirm={async () => {
        if (!subnet) return
        await remove.mutateAsync(subnet.id)
        notify.success(t('deleteSubnet.done', { cidr: subnet.cidr }))
        onDeleted?.()
      }}
    />
  )
}
