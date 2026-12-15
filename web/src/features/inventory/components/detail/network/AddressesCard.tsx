import { Network, Plus } from 'lucide-react'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'

import type { Asset, IPAddress as IPAddressRow } from '@/api/types'
import { DataTable, type DataTableColumn } from '@/components/data/DataTable'
import { IPAddress } from '@/components/data/IPAddress'
import { StatusBadge } from '@/components/data/StatusBadge'
import { Badge } from '@/components/ui/Badge'
import { Button } from '@/components/ui/Button'
import { Dialog } from '@/components/ui/Dialog'
import { EmptyState } from '@/components/ui/EmptyState'
import { SectionHeader } from '@/components/ui/SectionHeader'
import { EMPTY_VALUE } from '@/lib/format'
import { usePermission } from '@/lib/hooks/usePermission'
import { compareIPs } from '@/lib/ip'
import { PERMISSIONS } from '@/lib/permissions'

import { useAssetAddresses } from '../../../relatedApi'

import { AllocateIpDialog } from './AllocateIpDialog'

/** IP addresses assigned to or reserved for the asset, with "allocate IP". */
export function AddressesCard({ asset }: { asset: Pick<Asset, 'id' | 'name' | 'primary_ip'> }) {
  const { t } = useTranslation('inventory')
  const canAllocate = usePermission(PERMISSIONS.ipamWrite)
  const [allocating, setAllocating] = useState(false)
  const addresses = useAssetAddresses(asset.id, { enabled: true })
  const rows = useMemo(
    () =>
      addresses.data
        ? [...addresses.data.items].sort(
            (a, b) =>
              Number(b.is_primary) - Number(a.is_primary) || compareIPs(a.address, b.address),
          )
        : undefined,
    [addresses.data],
  )
  const columns = useMemo<DataTableColumn<IPAddressRow>[]>(
    () => [
      {
        id: 'address',
        header: t('network.address'),
        cell: (ip) => (
          <span className="flex items-center gap-1.5">
            <IPAddress value={ip.address} />
            {ip.is_primary ? <Badge tone="accent">{t('network.primaryBadge')}</Badge> : null}
          </span>
        ),
      },
      {
        id: 'status',
        header: t('columns.status'),
        cell: (ip) => <StatusBadge kind="ip" status={ip.status} />,
      },
      {
        id: 'subnet',
        header: t('network.subnet'),
        hideBelow: 'md',
        cell: (ip) =>
          ip.subnet ? (
            <Link
              to={`/ipam/subnets/${ip.subnet.id}`}
              className="font-mono text-[0.78rem] text-fg-muted underline-offset-2 hover:text-accent-ink hover:underline"
            >
              {ip.subnet.cidr}
            </Link>
          ) : (
            <span className="text-fg-faint">{t('network.noSubnet')}</span>
          ),
      },
      {
        id: 'interface',
        header: t('network.interface'),
        hideBelow: 'lg',
        cell: (ip) => (
          <span className="font-mono text-[0.78rem]">{ip.interface_name || EMPTY_VALUE}</span>
        ),
      },
      {
        id: 'dns',
        header: t('network.dnsName'),
        hideBelow: 'lg',
        cell: (ip) => (
          <span className="font-mono text-[0.78rem] break-all text-fg-muted">
            {ip.dns_name || EMPTY_VALUE}
          </span>
        ),
      },
      {
        id: 'source',
        header: t('columns.source'),
        hideBelow: 'xl',
        cell: (ip) => <span className="text-sm text-fg-muted">{t(`source.${ip.source}`)}</span>,
      },
    ],
    [t],
  )
  return (
    <section>
      <SectionHeader
        title={
          <span className="inline-flex items-center gap-2">
            <Network className="size-4 text-fg-subtle" aria-hidden />
            {t('network.addresses')}
          </span>
        }
        actions={
          canAllocate ? (
            <Button size="sm" variant="primary" icon={<Plus />} onClick={() => setAllocating(true)}>
              {t('network.allocate')}
            </Button>
          ) : null
        }
      />
      <DataTable<IPAddressRow>
        caption={t('network.addresses')}
        columns={columns}
        rows={rows}
        getRowId={(ip) => ip.id}
        loading={addresses.isPending}
        error={addresses.error}
        onRetry={() => void addresses.refetch()}
        density="compact"
        skeletonRows={2}
        empty={
          <EmptyState
            size="compact"
            icon={<Network />}
            title={t('network.emptyTitle')}
            description={t('network.emptyDescription')}
          />
        }
      />
      <Dialog open={allocating} onOpenChange={setAllocating}>
        {allocating ? <AllocateIpDialog asset={asset} onDone={() => setAllocating(false)} /> : null}
      </Dialog>
    </section>
  )
}
