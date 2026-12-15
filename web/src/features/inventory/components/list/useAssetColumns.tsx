import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import type { Asset, AssetKind } from '@/api/types'
import type { DataTableColumn } from '@/components/data/DataTable'
import { IPAddress } from '@/components/data/IPAddress'
import { StatusBadge } from '@/components/data/StatusBadge'
import { TagList } from '@/components/data/TagList'
import { ASSET_STATUS_SEVERITY } from '@/lib/status'

import { agentState } from '../../lib/format'
import { AgentState } from '../shared/AgentState'
import { LiveTraffic } from '../shared/LiveTraffic'
import { LiveUsage } from '../shared/LiveUsage'
import { Specs } from '../shared/Specs'

import { AssetNameCell } from './AssetNameCell'
import { PlacementCell } from './PlacementCell'

export interface AssetColumnsOptions {
  /** Kind of the list; `null` for mixed lists (children of a host). */
  kind: AssetKind | null
  /** Filter by tag when a tag chip is clicked. */
  onTagClick?: (tag: string) => void
  /** Client-side sorting (children tab) instead of the API's sort keys. */
  clientSort?: boolean
}

/**
 * Columns of the asset tables. Server-side sort keys follow docs/api.md §3
 * (name, status); mixed lists sort locally.
 */
export function useAssetColumns({
  kind,
  onTagClick,
  clientSort = false,
}: AssetColumnsOptions): DataTableColumn<Asset>[] {
  const { t } = useTranslation('inventory')
  return useMemo(() => {
    const columns: (DataTableColumn<Asset> | false)[] = [
      {
        id: 'status',
        header: t('columns.status'),
        sortKey: clientSort ? undefined : 'status',
        sortValue: clientSort ? (a) => ASSET_STATUS_SEVERITY[a.status] : undefined,
        width: '7.5rem',
        cell: (a) => <StatusBadge status={a.status} />,
      },
      {
        id: 'name',
        header: t('columns.name'),
        sortKey: clientSort ? undefined : 'name',
        sortValue: clientSort ? (a) => a.name.toLowerCase() : undefined,
        cell: (a) => <AssetNameCell asset={a} />,
      },
      kind === null && {
        id: 'kind',
        header: t('columns.kind'),
        sortValue: (a) => a.kind,
        hideBelow: 'md',
        cell: (a) => (
          <span className="text-sm whitespace-nowrap text-fg-muted">
            {t(`common:assetKind.${a.kind}`)}
          </span>
        ),
      },
      {
        id: 'ip',
        header: t('columns.primaryIp'),
        hideBelow: 'md',
        sortValue: clientSort ? (a) => a.primary_ip : undefined,
        cell: (a) => <IPAddress value={a.primary_ip} />,
      },
      kind !== null && {
        id: 'placement',
        header: kind === 'server' ? t('columns.location') : t('columns.host'),
        hideBelow: 'lg',
        cell: (a) => <PlacementCell asset={a} />,
      },
      {
        id: 'specs',
        header: t('columns.specs'),
        hideBelow: 'xl',
        cell: (a) => <Specs asset={a} layout="grid" />,
      },
      {
        id: 'usage',
        header: t('columns.usage'),
        width: '10rem',
        hideBelow: 'md',
        cell: (a) => <LiveUsage asset={a} />,
      },
      {
        id: 'traffic',
        header: t('columns.traffic'),
        align: 'right',
        hideBelow: 'lg',
        cell: (a) => <LiveTraffic asset={a} />,
      },
      kind !== 'container' && {
        id: 'agent',
        header: t('columns.agent'),
        hideBelow: 'lg',
        sortValue: clientSort ? (a) => agentState(a) : undefined,
        cell: (a) => <AgentState asset={a} />,
      },
      {
        id: 'tags',
        header: t('columns.tags'),
        hideBelow: 'xl',
        cell: (a) => <TagList tags={a.tags} max={2} onTagClick={onTagClick} className="min-w-36" />,
      },
    ]
    return columns.filter((c): c is DataTableColumn<Asset> => c !== false)
  }, [t, kind, onTagClick, clientSort])
}
