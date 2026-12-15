import { useTranslation } from 'react-i18next'
import { useNavigate } from 'react-router'

import type { Asset } from '@/api/types'
import { ConfirmDialog } from '@/components/ui/ConfirmDialog'
import { notify } from '@/components/ui/toast'

import { useDeleteAsset } from '../../api'
import { KIND_LIST_PATH, KIND_SECTION } from '../../lib/kinds'

/** Typed confirmation before deleting an asset; spells out what cascades. */
export function DeleteAssetDialog({
  asset,
  open,
  onOpenChange,
}: {
  asset: Pick<Asset, 'id' | 'kind' | 'name' | 'children_count' | 'primary_ip'>
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  const { t } = useTranslation('inventory')
  const navigate = useNavigate()
  const remove = useDeleteAsset()
  const section = KIND_SECTION[asset.kind]
  return (
    <ConfirmDialog
      open={open}
      onOpenChange={onOpenChange}
      title={t(`${section}.deleteTitle`, { name: asset.name })}
      description={t('delete.description')}
      confirmLabel={t(`${section}.delete`)}
      confirmationText={asset.name}
      loading={remove.isPending}
      onConfirm={async () => {
        await remove.mutateAsync(asset.id)
        notify.success(t('toast.deleted', { name: asset.name }))
        void navigate(KIND_LIST_PATH[asset.kind], { replace: true })
      }}
    >
      <ul className="flex list-disc flex-col gap-1 pl-5 text-sm text-fg-muted">
        {asset.children_count > 0 ? (
          <li className="font-medium text-down">
            {t('delete.children', { count: asset.children_count })}
          </li>
        ) : null}
        <li>{t('delete.addresses')}</li>
        <li>{t('delete.history')}</li>
      </ul>
    </ConfirmDialog>
  )
}
