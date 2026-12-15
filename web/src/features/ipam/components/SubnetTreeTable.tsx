import { ChevronRight } from 'lucide-react'
import { useMemo, useState, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useNavigate } from 'react-router'

import type { Subnet } from '@/api/types'
import { AssetLink } from '@/components/data/AssetLink'
import { DataTable, type DataTableColumn } from '@/components/data/DataTable'
import { IPAddress } from '@/components/data/IPAddress'
import { Badge } from '@/components/ui/Badge'
import { cn } from '@/lib/cn'
import { EMPTY_VALUE } from '@/lib/format'

import { flattenSubnetTree, type SubnetTreeNode, type SubnetTreeRow } from '../lib/subnetTree'
import { SubnetActionsMenu } from './SubnetActionsMenu'
import { SubnetUsageBar } from './SubnetUsageBar'
import { VersionBadge } from './VersionBadge'

const PAGE_SIZE = 100

export interface SubnetTreeTableProps {
  roots: readonly SubnetTreeNode[] | undefined
  collapsed: ReadonlySet<string>
  onToggle: (id: string) => void
  loading: boolean
  error: unknown
  onRetry: () => void
  canWrite: boolean
  onEdit: (subnet: Subnet) => void
  onDelete: (subnet: Subnet) => void
  empty: ReactNode
}

/**
 * Hierarchical subnet table: children are indented under the smallest
 * containing subnet and can be collapsed. Visible rows are paged client-side
 * so very large address plans stay fast.
 */
export function SubnetTreeTable({
  roots,
  collapsed,
  onToggle,
  loading,
  error,
  onRetry,
  canWrite,
  onEdit,
  onDelete,
  empty,
}: SubnetTreeTableProps) {
  const { t } = useTranslation('ipam')
  const navigate = useNavigate()
  const [offset, setOffset] = useState(0)
  const rows = useMemo(
    () => (roots ? flattenSubnetTree(roots, collapsed) : undefined),
    [roots, collapsed],
  )
  const safeOffset = rows && offset >= rows.length ? 0 : offset
  const pageRows = useMemo(
    () => rows?.slice(safeOffset, safeOffset + PAGE_SIZE),
    [rows, safeOffset],
  )

  const columns = useMemo<DataTableColumn<SubnetTreeRow>[]>(() => {
    const list: DataTableColumn<SubnetTreeRow>[] = [
      {
        id: 'cidr',
        header: t('subnets.columns.cidr'),
        cell: (row) => <CidrCell row={row} onToggle={onToggle} />,
      },
      {
        id: 'name',
        header: t('subnets.columns.name'),
        cell: ({ subnet }) => (
          <span className="flex min-w-0 items-center gap-1.5">
            <span className={cn('truncate', !subnet.name && 'text-fg-faint')}>
              {subnet.name || EMPTY_VALUE}
            </span>
            {subnet.is_public ? (
              <Badge tone="accent" variant="outline" className="shrink-0">
                {t('subnets.public')}
              </Badge>
            ) : null}
          </span>
        ),
        className: 'max-w-56',
      },
      {
        id: 'version',
        header: t('subnets.columns.version'),
        cell: ({ subnet }) => <VersionBadge version={subnet.version} />,
        hideBelow: 'sm',
      },
      {
        id: 'location',
        header: t('subnets.columns.location'),
        cell: ({ subnet }) => subnet.location?.name ?? <Faint />,
        hideBelow: 'xl',
      },
      {
        id: 'vlan',
        header: t('subnets.columns.vlan'),
        align: 'right',
        cell: ({ subnet }) => subnet.vlan_id ?? <Faint />,
        hideBelow: 'lg',
      },
      {
        id: 'gateway',
        header: t('subnets.columns.gateway'),
        cell: ({ subnet }) => <IPAddress value={subnet.gateway} />,
        hideBelow: 'xl',
      },
      {
        id: 'routed',
        header: t('subnets.columns.routedTo'),
        cell: ({ subnet }) =>
          subnet.routed_to ? <AssetLink asset={subnet.routed_to} /> : <Faint />,
        hideBelow: 'lg',
        className: 'max-w-48',
      },
      {
        id: 'usage',
        header: t('subnets.columns.usage'),
        cell: ({ subnet }) => <SubnetUsageBar usage={subnet.usage} cidr={subnet.cidr} />,
        width: '15rem',
        hideBelow: 'md',
      },
    ]
    if (canWrite) {
      list.push({
        id: 'actions',
        header: <span className="sr-only">{t('subnets.columns.actions')}</span>,
        align: 'right',
        width: '3rem',
        cell: ({ subnet }) => (
          <SubnetActionsMenu subnet={subnet} onEdit={onEdit} onDelete={onDelete} />
        ),
      })
    }
    return list
  }, [t, onToggle, canWrite, onEdit, onDelete])

  return (
    <DataTable
      caption={t('subnets.caption')}
      columns={columns}
      rows={pageRows}
      getRowId={(row) => row.subnet.id}
      loading={loading}
      error={error}
      onRetry={onRetry}
      onRowClick={(row) => void navigate(`/ipam/subnets/${row.subnet.id}`)}
      empty={empty}
      density="compact"
      pagination={
        rows && rows.length > PAGE_SIZE
          ? { total: rows.length, limit: PAGE_SIZE, offset: safeOffset, onOffsetChange: setOffset }
          : undefined
      }
    />
  )
}

function CidrCell({ row, onToggle }: { row: SubnetTreeRow; onToggle: (id: string) => void }) {
  const { t } = useTranslation('ipam')
  const { subnet, depth, childCount, expanded } = row
  return (
    <span className="flex min-w-0 items-center gap-1" style={{ paddingLeft: `${depth * 1.25}rem` }}>
      {childCount > 0 ? (
        <button
          type="button"
          aria-expanded={expanded}
          aria-label={t(expanded ? 'subnets.collapse' : 'subnets.expand', { cidr: subnet.cidr })}
          onClick={(e) => {
            e.stopPropagation()
            onToggle(subnet.id)
          }}
          className="grid size-5 shrink-0 place-items-center rounded-xs text-fg-subtle transition-colors hover:bg-surface-3 hover:text-fg"
        >
          <ChevronRight
            aria-hidden
            className={cn(
              'size-3.5 transition-transform duration-150 motion-reduce:transition-none',
              expanded && 'rotate-90',
            )}
          />
        </button>
      ) : (
        <span aria-hidden className="relative size-5 shrink-0">
          {depth > 0 ? (
            <span className="absolute top-1/2 left-1/2 h-px w-2 -translate-x-1/2 bg-line-strong" />
          ) : null}
        </span>
      )}
      <Link
        to={`/ipam/subnets/${subnet.id}`}
        onClick={(e) => e.stopPropagation()}
        className="truncate rounded-xs font-mono text-[0.8rem] font-medium text-fg underline-offset-2 hover:text-accent-ink hover:underline"
      >
        {subnet.cidr}
      </Link>
      {childCount > 0 && !expanded ? (
        <span className="shrink-0 rounded-xs bg-surface-2 px-1 numeric text-2xs text-fg-subtle">
          {t('subnets.hiddenChildren', { count: childCount })}
        </span>
      ) : null}
    </span>
  )
}

function Faint() {
  return <span className="text-fg-faint">{EMPTY_VALUE}</span>
}
