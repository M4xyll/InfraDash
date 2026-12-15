import { Layers, Plus } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useNavigate } from 'react-router'

import type { Asset, AssetDetail, AssetKind } from '@/api/types'
import { DataTable } from '@/components/data/DataTable'
import { Button } from '@/components/ui/Button'
import { EmptyState } from '@/components/ui/EmptyState'
import { SectionHeader } from '@/components/ui/SectionHeader'
import { usePermission } from '@/lib/hooks/usePermission'
import { PERMISSIONS } from '@/lib/permissions'

import { CHILD_KINDS, KIND_SECTION } from '../../../lib/kinds'
import { AssetFormSheet } from '../../form/AssetFormSheet'
import { useAssetColumns } from '../../list/useAssetColumns'

/** VMs and containers hosted by this asset, with live usage, and shortcuts to add more. */
export function ChildrenTab({ asset }: { asset: AssetDetail }) {
  const { t } = useTranslation('inventory')
  const navigate = useNavigate()
  const canWrite = usePermission(PERMISSIONS.assetsWrite)
  const [createKind, setCreateKind] = useState<AssetKind | null>(null)
  const [sheetOpen, setSheetOpen] = useState(false)
  const columns = useAssetColumns({ kind: null, clientSort: true })
  const childKinds = CHILD_KINDS[asset.kind]
  const parent = { id: asset.id, kind: asset.kind, name: asset.name, status: asset.status }

  const addButtons = canWrite
    ? childKinds.map((kind, i) => (
        <Button
          key={kind}
          size="sm"
          variant={i === 0 ? 'primary' : 'secondary'}
          icon={<Plus />}
          onClick={() => {
            setCreateKind(kind)
            setSheetOpen(true)
          }}
        >
          {t(`${KIND_SECTION[kind]}.add`)}
        </Button>
      ))
    : null

  return (
    <section>
      <SectionHeader
        title={t('children.title')}
        description={t('children.description', { count: asset.children.length })}
        actions={addButtons ? <>{[...addButtons].reverse()}</> : null}
      />
      <DataTable<Asset>
        caption={t('children.title')}
        columns={columns}
        rows={asset.children}
        getRowId={(a) => a.id}
        clientSort
        defaultClientSort="name"
        onRowClick={(a) => void navigate(`/assets/${a.id}`)}
        empty={
          <EmptyState
            size="compact"
            icon={<Layers />}
            title={t('children.emptyTitle')}
            description={t(`children.emptyDescription.${asset.kind}`)}
          />
        }
      />
      {canWrite && createKind ? (
        <AssetFormSheet
          open={sheetOpen}
          onOpenChange={setSheetOpen}
          mode={{ type: 'create', kind: createKind, parent }}
        />
      ) : null}
    </section>
  )
}
