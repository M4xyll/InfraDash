import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import { Combobox, type ComboboxOption } from '@/components/ui/Combobox'

import { useSubnetTreeData } from '../api'

const NO_FILTERS = {}

export interface SubnetFilterPickerProps {
  value: string | null
  onChange: (id: string | null) => void
  className?: string
}

/** Subnet selector for list filters (reuses the cached subnet list). */
export function SubnetFilterPicker({ value, onChange, className }: SubnetFilterPickerProps) {
  const { t } = useTranslation('ipam')
  const subnets = useSubnetTreeData(NO_FILTERS)
  const options = useMemo<ComboboxOption[]>(
    () =>
      (subnets.data?.items ?? []).map((s) => ({
        value: s.id,
        label: s.cidr,
        description: s.name || undefined,
        keywords: [s.name],
      })),
    [subnets.data],
  )
  return (
    <Combobox
      className={className}
      value={value}
      onChange={(v) => onChange(v)}
      options={options}
      loading={subnets.isPending}
      placeholder={t('addresses.filters.anySubnet')}
      searchPlaceholder={t('addresses.filters.searchSubnets')}
      emptyText={t('addresses.filters.noSubnets')}
      clearable
      size="sm"
      aria-label={t('addresses.filters.subnet')}
    />
  )
}
