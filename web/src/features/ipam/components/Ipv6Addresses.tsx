import { MapPin, Plus } from 'lucide-react'
import { useCallback, useState } from 'react'
import { useTranslation } from 'react-i18next'

import type { IPAddress, Subnet } from '@/api/types'
import { Button } from '@/components/ui/Button'
import { EmptyState } from '@/components/ui/EmptyState'
import { SectionHeader } from '@/components/ui/SectionHeader'

import { useAddressList } from '../api'
import type { CidrInfo } from '../lib/cidr'
import { formatAddress } from '../lib/cidr'
import { AddressEditor, type AddressEditorTarget } from './AddressEditor'
import { AddressesTable } from './AddressesTable'
import { ReleaseAddressDialog } from './ReleaseAddressDialog'

const PAGE_SIZE = 50

export interface Ipv6AddressesProps {
  subnet: Subnet
  info: CidrInfo
  canWrite: boolean
}

/** IPv6 subnets are far too large to map: list the recorded addresses instead. */
export function Ipv6Addresses({ subnet, info, canWrite }: Ipv6AddressesProps) {
  const { t } = useTranslation('ipam')
  const [offset, setOffset] = useState(0)
  const query = useAddressList({ subnet_id: subnet.id, limit: PAGE_SIZE, offset })
  const [editor, setEditor] = useState<{ open: boolean; target: AddressEditorTarget }>({
    open: false,
    target: { mode: 'create' },
  })
  const [releasing, setReleasing] = useState<{ open: boolean; ip: IPAddress | null }>({
    open: false,
    ip: null,
  })
  // Prefill the network prefix ("2001:db8:5::") so only the host part is typed.
  const create = useCallback(
    () =>
      setEditor({
        open: true,
        target: { mode: 'create', address: formatAddress(info.network, 6) },
      }),
    [info.network],
  )
  const edit = useCallback(
    (ip: IPAddress) => setEditor({ open: true, target: { mode: 'edit', ip } }),
    [],
  )
  const release = useCallback((ip: IPAddress) => setReleasing({ open: true, ip }), [])

  return (
    <section aria-labelledby="ipam-v6-title">
      <SectionHeader
        title={<span id="ipam-v6-title">{t('v6.title')}</span>}
        description={t('v6.description')}
        actions={
          canWrite ? (
            <Button icon={<Plus />} onClick={create}>
              {t('addresses.add')}
            </Button>
          ) : null
        }
      />
      <AddressesTable
        caption={t('v6.title')}
        hideSubnet
        rows={query.data?.items}
        loading={query.isFetching}
        error={query.error}
        onRetry={() => void query.refetch()}
        canWrite={canWrite}
        onEdit={edit}
        onRelease={release}
        empty={
          <EmptyState
            size="compact"
            icon={<MapPin />}
            title={t('v6.empty.title')}
            description={t('v6.empty.description')}
            action={
              canWrite ? (
                <Button size="sm" variant="primary" icon={<Plus />} onClick={create}>
                  {t('addresses.add')}
                </Button>
              ) : undefined
            }
          />
        }
        pagination={{
          total: query.data?.total ?? 0,
          limit: PAGE_SIZE,
          offset,
          onOffsetChange: setOffset,
        }}
      />
      <AddressEditor
        open={editor.open}
        onOpenChange={(open) => setEditor((e) => ({ ...e, open }))}
        target={editor.target}
      />
      <ReleaseAddressDialog
        ip={releasing.ip}
        open={releasing.open}
        onOpenChange={(open) => setReleasing((r) => ({ ...r, open }))}
      />
    </section>
  )
}
