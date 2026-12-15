import { useMemo, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'

import type { IPAddress } from '@/api/types'
import { AssetLink } from '@/components/data/AssetLink'
import { DataTable, type DataTableColumn } from '@/components/data/DataTable'
import { IPAddress as IPText } from '@/components/data/IPAddress'
import type { PaginationProps } from '@/components/data/Pagination'
import { StatusBadge } from '@/components/data/StatusBadge'
import { TimeAgo } from '@/components/data/TimeAgo'
import { Badge } from '@/components/ui/Badge'
import { cn } from '@/lib/cn'
import { EMPTY_VALUE, formatDateTime } from '@/lib/format'

import { AddressActionsMenu } from './AddressActionsMenu'

export interface AddressesTableProps {
  rows: readonly IPAddress[] | undefined
  loading: boolean
  error: unknown
  onRetry: () => void
  canWrite: boolean
  onEdit: (ip: IPAddress) => void
  onRelease: (ip: IPAddress) => void
  empty: ReactNode
  pagination?: PaginationProps
  /** Hide the subnet column (inside a subnet page). */
  hideSubnet?: boolean
  caption: string
}

/** Table of IP address records (global list and IPv6 subnet page). */
export function AddressesTable({
  rows,
  loading,
  error,
  onRetry,
  canWrite,
  onEdit,
  onRelease,
  empty,
  pagination,
  hideSubnet = false,
  caption,
}: AddressesTableProps) {
  const { t } = useTranslation('ipam')

  const columns = useMemo<DataTableColumn<IPAddress>[]>(() => {
    const list: (DataTableColumn<IPAddress> | null)[] = [
      {
        id: 'address',
        header: t('addresses.columns.address'),
        cell: (ip) => (
          <span className="flex min-w-0 items-center gap-1.5">
            <IPText value={ip.address} />
            {ip.is_primary ? (
              <Badge tone="accent" variant="outline">
                {t('addresses.primary')}
              </Badge>
            ) : null}
          </span>
        ),
      },
      {
        id: 'status',
        header: t('addresses.columns.status'),
        cell: (ip) => (
          <span className="flex flex-col items-start gap-0.5">
            <StatusBadge status={ip.status} kind="ip" />
            {ip.status === 'reserved' && ip.reserved_until ? (
              <span className="text-2xs text-fg-subtle">
                {t('addresses.until', { date: formatDateTime(ip.reserved_until) })}
              </span>
            ) : null}
          </span>
        ),
      },
      hideSubnet
        ? null
        : {
            id: 'subnet',
            header: t('addresses.columns.subnet'),
            hideBelow: 'lg',
            cell: (ip) =>
              ip.subnet ? (
                <Link
                  to={`/ipam/subnets/${ip.subnet.id}`}
                  onClick={(e) => e.stopPropagation()}
                  title={ip.subnet.name || undefined}
                  className="rounded-xs font-mono text-[0.78rem] text-fg-muted underline-offset-2 hover:text-accent-ink hover:underline"
                >
                  {ip.subnet.cidr}
                </Link>
              ) : (
                <span className="text-xs text-fg-faint">{t('addresses.noSubnet')}</span>
              ),
          },
      {
        id: 'asset',
        header: t('addresses.columns.asset'),
        className: 'max-w-56',
        cell: (ip) =>
          ip.asset ? (
            <span className="flex min-w-0 flex-col">
              <AssetLink asset={ip.asset} />
              {ip.interface_name ? (
                <span className="truncate font-mono text-2xs text-fg-subtle">
                  {ip.interface_name}
                </span>
              ) : null}
            </span>
          ) : (
            <Faint />
          ),
      },
      {
        id: 'dns',
        header: t('addresses.columns.dns'),
        hideBelow: 'md',
        className: 'max-w-60',
        cell: (ip) => (
          <span
            className={cn(
              'block truncate font-mono text-[0.78rem]',
              !ip.dns_name && 'text-fg-faint',
            )}
          >
            {ip.dns_name || EMPTY_VALUE}
          </span>
        ),
      },
      {
        id: 'description',
        header: t('addresses.columns.description'),
        hideBelow: 'xl',
        className: 'max-w-64',
        cell: (ip) => (
          <span className={cn('block truncate text-fg-muted', !ip.description && 'text-fg-faint')}>
            {ip.description || EMPTY_VALUE}
          </span>
        ),
      },
      {
        id: 'source',
        header: t('addresses.columns.source'),
        hideBelow: 'lg',
        cell: (ip) => <Badge variant="outline">{t(`source.${ip.source}`)}</Badge>,
      },
      {
        id: 'updated',
        header: t('addresses.columns.updated'),
        align: 'right',
        hideBelow: 'sm',
        cell: (ip) => <TimeAgo date={ip.updated_at} className="text-xs text-fg-subtle" />,
      },
      canWrite
        ? {
            id: 'actions',
            header: <span className="sr-only">{t('addresses.columns.actions')}</span>,
            align: 'right',
            width: '3rem',
            cell: (ip) => <AddressActionsMenu ip={ip} onEdit={onEdit} onRelease={onRelease} />,
          }
        : null,
    ]
    return list.filter((c): c is DataTableColumn<IPAddress> => c !== null)
  }, [t, hideSubnet, canWrite, onEdit, onRelease])

  return (
    <DataTable
      caption={caption}
      columns={columns}
      rows={rows}
      getRowId={(ip) => ip.id}
      loading={loading}
      error={error}
      onRetry={onRetry}
      onRowClick={canWrite ? onEdit : undefined}
      empty={empty}
      pagination={pagination}
      density="compact"
    />
  )
}

function Faint() {
  return <span className="text-fg-faint">{EMPTY_VALUE}</span>
}
