import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Combobox, type ComboboxOption } from '@/components/ui/Combobox'
import { useDebounce } from '@/lib/hooks/useDebounce'

import { useMonitor, useMonitorList } from '../../api'
import { MONITOR_TYPE_ICONS } from '../../lib/typeIcons'

export interface MonitorPickerProps {
  value: string | null
  onChange: (id: string | null) => void
  id?: string
  placeholder?: string
  className?: string
}

/** Searchable monitor selector (server-side search on GET /monitors?q=). */
export function MonitorPicker({ value, onChange, id, placeholder, className }: MonitorPickerProps) {
  const { t } = useTranslation('monitoring')
  const [search, setSearch] = useState('')
  const q = useDebounce(search, 250)
  const list = useMonitorList({ q: q || undefined, limit: 25, offset: 0 })
  const inList = list.data?.items.some((m) => m.id === value) ?? false
  // Resolve the label of a monitor that came from the URL and is not in the results.
  const selected = useMonitor(value && !inList ? value : undefined)

  const options = useMemo<ComboboxOption[]>(
    () =>
      (list.data?.items ?? []).map((m) => {
        const Icon = MONITOR_TYPE_ICONS[m.type]
        return {
          value: m.id,
          label: m.name,
          description: <span className="font-mono">{m.target}</span>,
          icon: <Icon aria-hidden />,
        }
      }),
    [list.data],
  )

  return (
    <Combobox
      id={id}
      value={value}
      onChange={(next) => onChange(next)}
      options={options}
      onSearchChange={setSearch}
      loading={list.isFetching}
      selectedLabel={selected.data?.name}
      placeholder={placeholder ?? t('filters.anyMonitor')}
      searchPlaceholder={t('filters.searchMonitors')}
      emptyText={t('filters.noMonitors')}
      clearable
      className={className}
    />
  )
}
