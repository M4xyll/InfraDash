import { Bookmark, Pencil, Plus, Unlink } from 'lucide-react'
import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import type { IPStatus, SubnetSlot } from '@/api/types'
import { AssetLink } from '@/components/data/AssetLink'
import { StatusBadge } from '@/components/data/StatusBadge'
import { TimeAgo } from '@/components/data/TimeAgo'
import { Button } from '@/components/ui/Button'
import { CopyButton } from '@/components/ui/CopyButton'
import { formatDateTime } from '@/lib/format'

import { isActionableSlot } from '../../lib/slotStyles'

export interface SlotDetailsProps {
  slot: SubnetSlot | null
  canWrite: boolean
  onAssign: (slot: SubnetSlot, status: IPStatus) => void
  onEdit: (slot: SubnetSlot) => void
  onRelease: (slot: SubnetSlot) => void
}

/**
 * Details of the selected cell, with its actions. This is the accessible
 * counterpart of the hover card: keyboard and touch users get everything here.
 */
export function SlotDetails({ slot, canWrite, onAssign, onEdit, onRelease }: SlotDetailsProps) {
  const { t } = useTranslation('ipam')
  if (!slot) {
    return <p className="text-sm text-fg-subtle">{t('grid.details.none')}</p>
  }
  const ip = slot.ip
  return (
    <div className="flex flex-col gap-3" aria-live="polite">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <span className="flex items-center gap-0.5">
          <span className="font-mono text-md font-medium text-fg">{slot.address}</span>
          <CopyButton value={slot.address} size="xs" className="[&_svg]:size-3.5" />
        </span>
        <StatusBadge status={slot.status} kind="ip" />
      </div>

      {ip ? (
        <dl className="grid grid-cols-[auto_minmax(0,1fr)] gap-x-3 gap-y-1.5 text-sm">
          <Item label={t('address.asset')}>{ip.asset ? <AssetLink asset={ip.asset} /> : null}</Item>
          <Item label={t('address.interface')} mono>
            {ip.interface_name}
          </Item>
          <Item label={t('address.dnsName')} mono>
            {ip.dns_name}
          </Item>
          <Item label={t('address.mac')} mono>
            {ip.mac}
          </Item>
          {ip.reserved_until ? (
            <Item label={t('address.reservedUntil')}>{formatDateTime(ip.reserved_until)}</Item>
          ) : null}
          <Item label={t('address.description')}>{ip.description}</Item>
          <Item label={t('addresses.columns.source')}>{t(`source.${ip.source}`)}</Item>
          <Item label={t('addresses.columns.updated')}>
            <TimeAgo date={ip.updated_at} />
          </Item>
        </dl>
      ) : (
        <p className="text-sm text-fg-subtle">{t(`grid.details.${slot.status}`)}</p>
      )}

      {canWrite && isActionableSlot(slot.status) ? (
        <div className="flex flex-wrap gap-2 pt-1">
          {ip ? (
            <>
              <Button size="sm" icon={<Pencil />} onClick={() => onEdit(slot)}>
                {t('grid.details.edit')}
              </Button>
              <Button size="sm" variant="ghost" icon={<Unlink />} onClick={() => onRelease(slot)}>
                {t('addresses.release')}
              </Button>
            </>
          ) : slot.status === 'not_ours' ? (
            <Button
              size="sm"
              variant="primary"
              icon={<Plus />}
              onClick={() => onAssign(slot, 'assigned')}
            >
              {t('grid.details.assignAnyway')}
            </Button>
          ) : (
            <>
              <Button
                size="sm"
                variant="primary"
                icon={<Plus />}
                onClick={() => onAssign(slot, 'assigned')}
              >
                {t('grid.details.assign')}
              </Button>
              <Button size="sm" icon={<Bookmark />} onClick={() => onAssign(slot, 'reserved')}>
                {t('grid.details.reserve')}
              </Button>
            </>
          )}
        </div>
      ) : null}
    </div>
  )
}

function Item({ label, mono, children }: { label: string; mono?: boolean; children: ReactNode }) {
  if (children === null || children === undefined || children === '') return null
  return (
    <>
      <dt className="text-xs leading-5 text-fg-subtle">{label}</dt>
      <dd className={mono ? 'truncate font-mono text-[0.78rem] leading-5' : 'min-w-0 break-words'}>
        {children}
      </dd>
    </>
  )
}
