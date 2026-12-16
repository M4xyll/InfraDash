import { ArrowLeft, ClipboardList, Network, WandSparkles } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useNavigate, useParams, useSearchParams } from 'react-router'

import { hasStatus } from '@/api/errors'
import { useTopbarCrumb } from '@/components/layout/crumbStore'
import { Badge } from '@/components/ui/Badge'
import { Button } from '@/components/ui/Button'
import { EmptyState } from '@/components/ui/EmptyState'
import { ErrorState } from '@/components/ui/ErrorState'
import { PageHeader } from '@/components/ui/PageHeader'
import { Skeleton } from '@/components/ui/Skeleton'
import { usePermission } from '@/lib/hooks/usePermission'
import { PERMISSIONS } from '@/lib/permissions'

import { useSubnet } from '../api'
import { AllocateDialog } from '../components/AllocateDialog'
import { DeleteSubnetDialog } from '../components/DeleteSubnetDialog'
import { FreeAddressesDialog } from '../components/FreeAddressesDialog'
import { RangesSection } from '../components/RangesSection'
import { SubnetAddressMap } from '../components/grid/SubnetAddressMap'
import { Ipv6Addresses } from '../components/Ipv6Addresses'
import { SubnetActionsMenu } from '../components/SubnetActionsMenu'
import { SubnetFormSheet } from '../components/SubnetFormSheet'
import { SubnetOverview } from '../components/SubnetOverview'
import { VersionBadge } from '../components/VersionBadge'
import { useIpamRealtime } from '../hooks/useIpamRealtime'
import { parseCidr } from '../lib/cidr'
import { pageForAddress } from '../lib/gridPaging'

/** /ipam/subnets/:id: usage, properties and the address map. */
export function SubnetPage() {
  const { t } = useTranslation('ipam')
  const { id } = useParams()
  const navigate = useNavigate()
  const [, setSearchParams] = useSearchParams()
  const canWrite = usePermission(PERMISSIONS.ipamWrite)
  const query = useSubnet(id)
  const subnet = query.data
  useTopbarCrumb(subnet?.cidr)
  useIpamRealtime()

  const [dialog, setDialog] = useState<'edit' | 'delete' | 'allocate' | 'free' | null>(null)
  const [reveal, setReveal] = useState<{ address: string; nonce: number } | null>(null)
  const setOpen = (name: typeof dialog) => (open: boolean) => setDialog(open ? name : null)

  if (query.isPending) return <SubnetPageSkeleton />
  if (!subnet) {
    if (hasStatus(query.error, 404)) {
      return (
        <EmptyState
          icon={<Network />}
          title={t('detail.notFound')}
          description={t('detail.notFoundHint')}
          action={
            <Button asChild>
              <Link to="/ipam">
                <ArrowLeft aria-hidden />
                {t('detail.backToList')}
              </Link>
            </Button>
          }
        />
      )
    }
    return <ErrorState error={query.error} onRetry={() => void query.refetch()} />
  }

  const info = parseCidr(subnet.cidr)
  return (
    <>
      <PageHeader
        title={<span className="font-mono text-[1.35rem] tracking-normal">{subnet.cidr}</span>}
        documentTitle={subnet.name ? `${subnet.cidr} · ${subnet.name}` : subnet.cidr}
        description={subnet.name || undefined}
        meta={
          <span className="flex items-center gap-1.5">
            <VersionBadge version={subnet.version} />
            {subnet.is_public ? (
              <Badge tone="accent" variant="outline">
                {t('subnets.public')}
              </Badge>
            ) : null}
            {subnet.vlan_id !== null ? (
              <Badge mono>{t('detail.vlanBadge', { id: subnet.vlan_id })}</Badge>
            ) : null}
          </span>
        }
        actions={
          <>
            <Button icon={<ClipboardList />} onClick={() => setDialog('free')}>
              {t('detail.copyFree')}
            </Button>
            {canWrite ? (
              <>
                <SubnetActionsMenu
                  subnet={subnet}
                  variant="button"
                  onEdit={() => setDialog('edit')}
                  onDelete={() => setDialog('delete')}
                />
                <Button
                  variant="primary"
                  icon={<WandSparkles />}
                  onClick={() => setDialog('allocate')}
                >
                  {t('detail.allocate')}
                </Button>
              </>
            ) : null}
          </>
        }
      />
      <div className="flex flex-col gap-6">
        <SubnetOverview subnet={subnet} />
        <RangesSection subnet={subnet} canWrite={canWrite} />
        {info && subnet.version === 4 ? (
          <SubnetAddressMap subnet={subnet} info={info} canWrite={canWrite} reveal={reveal} />
        ) : info ? (
          <Ipv6Addresses subnet={subnet} info={info} canWrite={canWrite} />
        ) : null}
      </div>

      <FreeAddressesDialog
        subnet={subnet}
        open={dialog === 'free'}
        onOpenChange={setOpen('free')}
      />
      {canWrite ? (
        <>
          <AllocateDialog
            subnet={subnet}
            open={dialog === 'allocate'}
            onOpenChange={setOpen('allocate')}
            onAllocated={(ip) => {
              // Move the grid to the block of the new address, then select it.
              const target = info ? pageForAddress(info, ip.address) : null
              if (target !== null) setSearchParams(pageParam(target), { replace: true })
              setReveal({ address: ip.address, nonce: Date.now() })
            }}
          />
          <SubnetFormSheet
            subnet={subnet}
            open={dialog === 'edit'}
            onOpenChange={setOpen('edit')}
          />
          <DeleteSubnetDialog
            subnet={subnet}
            open={dialog === 'delete'}
            onOpenChange={setOpen('delete')}
            onDeleted={() => void navigate('/ipam', { replace: true })}
          />
        </>
      ) : null}
    </>
  )
}

/** Updater of the grid's 1-based `page` URL parameter. */
function pageParam(page: number) {
  return (prev: URLSearchParams) => {
    const next = new URLSearchParams(prev)
    if (page === 0) next.delete('page')
    else next.set('page', String(page + 1))
    return next
  }
}

function SubnetPageSkeleton() {
  return (
    <div aria-hidden className="flex flex-col gap-6">
      <div className="flex flex-col gap-2 pb-5">
        <Skeleton className="h-7 w-56" />
        <Skeleton className="h-4 w-32" />
      </div>
      <Skeleton className="h-48 w-full rounded-lg" />
      <Skeleton className="h-[28rem] w-full rounded-lg" />
    </div>
  )
}
