import { MapPin, Plus } from 'lucide-react'
import { useCallback, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import type { AddressListParams, IPAddress, IPStatus, Source } from '@/api/types'
import { FilterChips } from '@/components/data/FilterChips'
import { SearchInput } from '@/components/data/SearchInput'
import { useListParams } from '@/components/data/useListParams'
import { AssetPicker } from '@/components/forms/AssetPicker'
import { StatusDot } from '@/components/data/StatusDot'
import { Button } from '@/components/ui/Button'
import { EmptyState } from '@/components/ui/EmptyState'
import { Toolbar, ToolbarGroup } from '@/components/ui/Toolbar'

import { useAddressList } from '../api'
import { IP_STATUSES } from '../lib/addressSchema'
import { AddressesTable } from './AddressesTable'
import { ReleaseAddressDialog } from './ReleaseAddressDialog'
import { SubnetFilterPicker } from './SubnetFilterPicker'

const SOURCES: readonly Source[] = ['manual', 'agent', 'proxmox']
const FILTER_KEYS = ['status', 'version', 'source', 'subnet_id', 'asset_id'] as const

export interface AddressesTabProps {
  canWrite: boolean
  onCreate: () => void
  onEdit: (ip: IPAddress) => void
}

/** Global address search with status, version, source, subnet and asset filters. */
export function AddressesTab({ canWrite, onCreate, onEdit }: AddressesTabProps) {
  const { t } = useTranslation('ipam')
  const list = useListParams({ filters: FILTER_KEYS })
  const { filters } = list
  const params = useMemo<AddressListParams>(
    () => ({
      q: list.q || undefined,
      status: (filters.status as IPStatus | undefined) ?? undefined,
      version: filters.version === '4' ? 4 : filters.version === '6' ? 6 : undefined,
      source: (filters.source as Source | undefined) ?? undefined,
      subnet_id: filters.subnet_id,
      asset_id: filters.asset_id,
      limit: list.limit,
      offset: list.offset,
    }),
    [list.q, list.limit, list.offset, filters],
  )
  const query = useAddressList(params)

  const [releasing, setReleasing] = useState<{ open: boolean; ip: IPAddress | null }>({
    open: false,
    ip: null,
  })
  const onRelease = useCallback((ip: IPAddress) => setReleasing({ open: true, ip }), [])

  const empty = list.isFiltered ? (
    <EmptyState
      size="compact"
      icon={<MapPin />}
      title={t('addresses.empty.filtered')}
      action={
        <Button size="sm" onClick={list.clearFilters}>
          {t('common:filters.clearAll')}
        </Button>
      }
    />
  ) : (
    <EmptyState
      icon={<MapPin />}
      title={t('addresses.empty.title')}
      description={t('addresses.empty.description')}
      action={
        canWrite ? (
          <Button variant="primary" icon={<Plus />} onClick={onCreate}>
            {t('addresses.add')}
          </Button>
        ) : undefined
      }
    />
  )

  return (
    <>
      <Toolbar aria-label={t('addresses.toolbar')} className="flex-col items-stretch gap-3">
        <ToolbarGroup>
          <SearchInput
            value={list.q}
            onChange={list.setQ}
            placeholder={t('addresses.search')}
            className="sm:w-80"
          />
          <SubnetFilterPicker
            value={filters.subnet_id ?? null}
            onChange={(id) => list.setFilter('subnet_id', id)}
            className="sm:w-56"
          />
          <AssetPicker
            value={filters.asset_id ?? null}
            onChange={(id) => list.setFilter('asset_id', id)}
            placeholder={t('addresses.filters.anyAsset')}
            aria-label={t('addresses.filters.asset')}
            className="sm:w-56"
          />
        </ToolbarGroup>
        <ToolbarGroup className="gap-x-4">
          <FilterChips
            label={t('addresses.filters.status')}
            value={(filters.status as IPStatus | undefined) ?? null}
            onChange={(v) => list.setFilter('status', v)}
            options={IP_STATUSES.map((s) => ({
              value: s,
              label: t(`common:status.ip.${s}`),
              icon: <StatusDot status={s} kind="ip" size="sm" />,
            }))}
          />
          <FilterChips
            label={t('addresses.filters.version')}
            value={(filters.version as '4' | '6' | undefined) ?? null}
            onChange={(v) => list.setFilter('version', v)}
            options={[
              { value: '4', label: 'IPv4' },
              { value: '6', label: 'IPv6' },
            ]}
          />
          <FilterChips
            label={t('addresses.filters.source')}
            value={(filters.source as Source | undefined) ?? null}
            onChange={(v) => list.setFilter('source', v)}
            options={SOURCES.map((s) => ({ value: s, label: t(`source.${s}`) }))}
          />
        </ToolbarGroup>
      </Toolbar>
      <AddressesTable
        caption={t('addresses.caption')}
        rows={query.data?.items}
        loading={query.isFetching}
        error={query.error}
        onRetry={() => void query.refetch()}
        canWrite={canWrite}
        onEdit={onEdit}
        onRelease={onRelease}
        empty={empty}
        pagination={{
          total: query.data?.total ?? 0,
          limit: list.limit,
          offset: list.offset,
          onOffsetChange: list.setOffset,
          onLimitChange: list.setLimit,
        }}
      />
      <ReleaseAddressDialog
        ip={releasing.ip}
        open={releasing.open}
        onOpenChange={(open) => setReleasing((r) => ({ ...r, open }))}
      />
    </>
  )
}
