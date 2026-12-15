import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { api } from '@/api/client'
import { queryRoots } from '@/api/queryKeys'
import type { Asset, AssetKind, List } from '@/api/types'
import { AssetIcon } from '@/components/data/AssetIcon'
import { Combobox, type ComboboxOption } from '@/components/ui/Combobox'
import { useDebounce } from '@/lib/hooks/useDebounce'

import type { AssetChoice } from '../../lib/wizard'

export interface AgentlessAssetPickerProps {
  value: AssetChoice | null
  onChange: (asset: AssetChoice | null) => void
  /** Kinds offered (servers only for a VM host; servers and VMs otherwise). */
  kinds: readonly AssetKind[]
  /** Hide assets that already have an active agent (the server would refuse a second one). */
  withoutAgent?: boolean
  placeholder: string
  id?: string
  'aria-invalid'?: boolean
  'aria-describedby'?: string
}

/**
 * Asset search for the wizard. The shared AssetPicker cannot filter on the
 * agent, so this one hides machines that already report through an agent.
 */
export function AgentlessAssetPicker({
  value,
  onChange,
  kinds,
  withoutAgent = false,
  placeholder,
  id,
  ...aria
}: AgentlessAssetPickerProps) {
  const { t } = useTranslation('agents')
  const [search, setSearch] = useState('')
  const q = useDebounce(search, 250)
  const kind = kinds.length === 1 ? kinds[0] : undefined
  const list = useQuery({
    queryKey: [...queryRoots.assets, 'agent-picker', { q, kind }] as const,
    queryFn: ({ signal }) =>
      api.get<List<Asset>>('/assets', { params: { q, kind, limit: 50, sort: 'name' }, signal }),
    placeholderData: keepPreviousData,
    staleTime: 15_000,
  })
  const assets = (list.data?.items ?? []).filter(
    (a) => kinds.includes(a.kind) && !(withoutAgent && a.agent?.status === 'active'),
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
      value={value?.id ?? null}
      onChange={(v) => {
        const asset = assets.find((a) => a.id === v)
        onChange(asset ? { id: asset.id, name: asset.name, kind: asset.kind } : null)
      }}
      onSearchChange={setSearch}
      options={options}
      loading={list.isFetching}
      selectedLabel={value?.name}
      placeholder={placeholder}
      searchPlaceholder={t('common:pickers.searchAssets')}
      emptyText={withoutAgent ? t('wizard.target.noAgentless') : t('common:pickers.noAssets')}
      clearable
      {...aria}
    />
  )
}
