import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { api } from '@/api/client'
import type { Asset, AssetDetail, AssetKind, AssetRef, List } from '@/api/types'
import { AssetIcon } from '@/components/data/AssetIcon'
import { Combobox, type ComboboxOption } from '@/components/ui/Combobox'
import { useDebounce } from '@/lib/hooks/useDebounce'

export interface AssetPickerProps {
  value: string | null
  onChange: (id: string | null, asset: Asset | null) => void
  onBlur?: () => void
  /** Restrict to one kind (API filter). */
  kind?: AssetKind
  /** Restrict to several kinds (filtered client-side, e.g. ['server', 'vm'] for a container parent). */
  kinds?: readonly AssetKind[]
  /** Exclude an asset (e.g. itself when choosing a parent). */
  excludeId?: string
  /** Known label of the current value, avoids a lookup (e.g. from an AssetRef). */
  selected?: Pick<AssetRef, 'id' | 'name' | 'kind'> | null
  placeholder?: string
  clearable?: boolean
  disabled?: boolean
  id?: string
  className?: string
  'aria-invalid'?: boolean
  'aria-describedby'?: string
}

/** Searchable asset selector backed by GET /assets?q=&kind=. */
export function AssetPicker({
  value,
  onChange,
  onBlur,
  kind,
  kinds,
  excludeId,
  selected,
  placeholder,
  clearable = true,
  disabled,
  id,
  className,
  ...aria
}: AssetPickerProps) {
  const { t } = useTranslation()
  const [search, setSearch] = useState('')
  const q = useDebounce(search, 250)
  const list = useQuery({
    queryKey: ['assets', 'picker', { q, kind }],
    queryFn: ({ signal }) =>
      api.get<List<Asset>>('/assets', { params: { q, kind, limit: 25, sort: 'name' }, signal }),
    placeholderData: keepPreviousData,
    staleTime: 30_000,
  })
  const needsLookup = Boolean(value) && !selected && !list.data?.items.some((a) => a.id === value)
  const lookup = useQuery({
    queryKey: ['assets', 'detail', value],
    queryFn: ({ signal }) => api.get<AssetDetail>(`/assets/${value}`, { signal }),
    enabled: needsLookup,
    staleTime: 60_000,
  })

  const assets = (list.data?.items ?? []).filter(
    (a) => a.id !== excludeId && (!kinds || kinds.includes(a.kind)),
  )
  const options: ComboboxOption[] = assets.map((a) => ({
    value: a.id,
    label: a.name,
    description: [t(`common:assetKind.${a.kind}`), a.primary_ip, a.location?.name]
      .filter(Boolean)
      .join(' · '),
    icon: <AssetIcon kind={a.kind} subtype={a.subtype} size="sm" />,
  }))

  return (
    <Combobox
      id={id}
      className={className}
      value={value}
      onChange={(v) => onChange(v, assets.find((a) => a.id === v) ?? null)}
      onSearchChange={setSearch}
      options={options}
      loading={list.isFetching}
      selectedLabel={selected?.name ?? lookup.data?.name}
      placeholder={placeholder ?? t('common:pickers.asset')}
      searchPlaceholder={t('common:pickers.searchAssets')}
      emptyText={t('common:pickers.noAssets')}
      clearable={clearable}
      disabled={disabled}
      onBlur={onBlur}
      {...aria}
    />
  )
}
