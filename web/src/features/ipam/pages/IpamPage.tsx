import { Layers, MapPin, Plus } from 'lucide-react'
import { useCallback, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useSearchParams } from 'react-router'

import type { IPAddress, Subnet } from '@/api/types'
import { Button } from '@/components/ui/Button'
import { PageHeader } from '@/components/ui/PageHeader'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/Tabs'
import { usePermission } from '@/lib/hooks/usePermission'
import { PERMISSIONS } from '@/lib/permissions'

import { useIpamSummary } from '../api'
import { AddressEditor, type AddressEditorTarget } from '../components/AddressEditor'
import { AddressesTab } from '../components/AddressesTab'
import { IpamSummaryTiles } from '../components/IpamSummaryTiles'
import { SubnetFormSheet } from '../components/SubnetFormSheet'
import { SubnetsTab } from '../components/SubnetsTab'
import { useCreateParam } from '../hooks/useCreateParam'
import { useIpamRealtime } from '../hooks/useIpamRealtime'
import { useV4Capacity } from '../hooks/useV4Capacity'

type Tab = 'subnets' | 'addresses'

/** /ipam: summary, subnet tree and global address search. */
export function IpamPage() {
  const { t } = useTranslation('ipam')
  const canWrite = usePermission(PERMISSIONS.ipamWrite)
  const [params, setParams] = useSearchParams()
  const tab: Tab = params.get('tab') === 'addresses' ? 'addresses' : 'subnets'
  const summary = useIpamSummary()
  const v4 = useV4Capacity()
  useIpamRealtime()

  const [createRequested, clearCreate] = useCreateParam()
  const [subnetSheet, setSubnetSheet] = useState<{ open: boolean; subnet: Subnet | null }>({
    open: false,
    subnet: null,
  })
  // ?create=1 (command palette) opens the create sheet once permissions are known.
  const subnetSheetOpen = subnetSheet.open || (createRequested && canWrite)
  const [addressEditor, setAddressEditor] = useState<{
    open: boolean
    target: AddressEditorTarget
  }>({ open: false, target: { mode: 'create' } })

  const openCreateSubnet = useCallback(() => setSubnetSheet({ open: true, subnet: null }), [])
  const openEditSubnet = useCallback((subnet: Subnet) => setSubnetSheet({ open: true, subnet }), [])
  const openCreateAddress = useCallback(
    () => setAddressEditor({ open: true, target: { mode: 'create' } }),
    [],
  )
  const openEditAddress = useCallback(
    (ip: IPAddress) => setAddressEditor({ open: true, target: { mode: 'edit', ip } }),
    [],
  )

  const setTab = (value: string) =>
    setParams(
      (prev) => {
        const next = new URLSearchParams(prev)
        if (value === 'addresses') next.set('tab', 'addresses')
        else next.delete('tab')
        return next
      },
      { replace: true },
    )

  return (
    <>
      <PageHeader
        title={t('ipam.title')}
        description={t('ipam.description')}
        actions={
          canWrite ? (
            tab === 'subnets' ? (
              <Button variant="primary" icon={<Plus />} onClick={openCreateSubnet}>
                {t('subnets.add')}
              </Button>
            ) : (
              <Button variant="primary" icon={<Plus />} onClick={openCreateAddress}>
                {t('addresses.add')}
              </Button>
            )
          ) : null
        }
      />
      <div className="flex flex-col gap-6">
        <IpamSummaryTiles
          summary={summary.data}
          capacity={v4.capacity}
          capacityPending={v4.isPending}
          loading={summary.isPending}
          error={summary.error}
          onRetry={() => void summary.refetch()}
        />
        <Tabs value={tab} onValueChange={setTab}>
          <TabsList aria-label={t('tabs.label')}>
            <TabsTrigger value="subnets" icon={<Layers />} count={summary.data?.subnets}>
              {t('tabs.subnets')}
            </TabsTrigger>
            <TabsTrigger value="addresses" icon={<MapPin />} count={summary.data?.addresses}>
              {t('tabs.addresses')}
            </TabsTrigger>
          </TabsList>
          <TabsContent value="subnets">
            <SubnetsTab canWrite={canWrite} onCreate={openCreateSubnet} onEdit={openEditSubnet} />
          </TabsContent>
          <TabsContent value="addresses">
            <AddressesTab
              canWrite={canWrite}
              onCreate={openCreateAddress}
              onEdit={openEditAddress}
            />
          </TabsContent>
        </Tabs>
      </div>

      <SubnetFormSheet
        open={subnetSheetOpen}
        onOpenChange={(open) => {
          if (!open) clearCreate()
          setSubnetSheet((s) => ({ ...s, open }))
        }}
        subnet={subnetSheet.subnet}
      />
      <AddressEditor
        open={addressEditor.open}
        onOpenChange={(open) => setAddressEditor((s) => ({ ...s, open }))}
        target={addressEditor.target}
      />
    </>
  )
}
