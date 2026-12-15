import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { MapPin } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { api } from '@/api/client'
import type { List, Location, NamedRef } from '@/api/types'
import { Combobox, type ComboboxOption } from '@/components/ui/Combobox'
import { useDebounce } from '@/lib/hooks/useDebounce'

export interface LocationPickerProps {
  value: string | null
  onChange: (id: string | null, location: Location | null) => void
  onBlur?: () => void
  /** Known label of the current value (e.g. asset.location). */
  selected?: NamedRef | null
  placeholder?: string
  clearable?: boolean
  disabled?: boolean
  id?: string
  className?: string
  'aria-invalid'?: boolean
  'aria-describedby'?: string
}

/** Searchable location selector backed by GET /locations?q=. */
export function LocationPicker({
  value,
  onChange,
  onBlur,
  selected,
  placeholder,
  clearable = true,
  disabled,
  id,
  className,
  ...aria
}: LocationPickerProps) {
  const { t } = useTranslation()
  const [search, setSearch] = useState('')
  const q = useDebounce(search, 250)
  const list = useQuery({
    queryKey: ['locations', 'picker', { q }],
    queryFn: ({ signal }) =>
      api.get<List<Location>>('/locations', { params: { q, limit: 50 }, signal }),
    placeholderData: keepPreviousData,
    staleTime: 60_000,
  })
  const locations = list.data?.items ?? []
  const options: ComboboxOption[] = locations.map((l) => ({
    value: l.id,
    label: l.name,
    description: [t(`common:locationKind.${l.kind}`), l.city, l.provider]
      .filter(Boolean)
      .join(' · '),
    icon: <MapPin />,
  }))
  return (
    <Combobox
      id={id}
      className={className}
      value={value}
      onChange={(v) => onChange(v, locations.find((l) => l.id === v) ?? null)}
      onSearchChange={setSearch}
      options={options}
      loading={list.isFetching}
      selectedLabel={selected?.name}
      placeholder={placeholder ?? t('common:pickers.location')}
      searchPlaceholder={t('common:pickers.searchLocations')}
      emptyText={t('common:pickers.noLocations')}
      clearable={clearable}
      disabled={disabled}
      onBlur={onBlur}
      {...aria}
    />
  )
}
