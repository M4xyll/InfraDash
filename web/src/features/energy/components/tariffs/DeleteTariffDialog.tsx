import { useTranslation } from 'react-i18next'

import type { EnergyTariff } from '@/api/types'
import { ConfirmDialog } from '@/components/ui/ConfirmDialog'
import { notify } from '@/components/ui/toast'

import { useDeleteTariff } from '../../api'
import { formatPrice } from '../../lib/money'

/**
 * Confirms deleting a price. Costs are computed from the tariff history, so
 * the hours it covered are re-priced with the previous price (or none).
 */
export function DeleteTariffDialog({
  tariff,
  open,
  onOpenChange,
}: {
  tariff: EnergyTariff | null
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  const { t } = useTranslation('energy')
  const remove = useDeleteTariff()
  const price = tariff ? formatPrice(tariff.price_per_kwh, tariff.currency) : ''
  return (
    <ConfirmDialog
      open={open}
      onOpenChange={onOpenChange}
      title={t('tariffDelete.title', { price })}
      description={t('tariffDelete.description')}
      confirmLabel={t('tariffDelete.confirm')}
      onConfirm={async () => {
        if (!tariff) return
        await remove.mutateAsync(tariff.id)
        notify.success(t('tariffDelete.done'))
      }}
    />
  )
}
