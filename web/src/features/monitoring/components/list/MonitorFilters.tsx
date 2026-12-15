import { useId } from 'react'
import { useTranslation } from 'react-i18next'

import type { MonitorStatus, MonitorType, StatusSummary } from '@/api/types'
import { FilterChips } from '@/components/data/FilterChips'
import { SearchInput } from '@/components/data/SearchInput'
import { StatusDot } from '@/components/data/StatusDot'
import { AssetPicker } from '@/components/forms/AssetPicker'
import { Toolbar, ToolbarGroup } from '@/components/ui/Toolbar'
import { MONITOR_STATUSES, statusLabelKey } from '@/lib/status'

import { MONITOR_TYPES } from '../../lib/monitorSchema'

export interface MonitorFilterValues {
  q: string
  status: MonitorStatus | null
  type: MonitorType | null
  assetId: string | null
}

export interface MonitorFiltersProps {
  values: MonitorFilterValues
  counts: StatusSummary['monitors'] | undefined
  onSearch: (q: string) => void
  onStatus: (status: MonitorStatus | null) => void
  onType: (type: MonitorType | null) => void
  onAsset: (assetId: string | null) => void
}

/** Search, status / type chips and asset filter of the monitors table (URL-backed). */
export function MonitorFilters({
  values,
  counts,
  onSearch,
  onStatus,
  onType,
  onAsset,
}: MonitorFiltersProps) {
  const { t } = useTranslation('monitoring')
  const assetId = useId()
  return (
    <Toolbar aria-label={t('filters.label')} className="gap-x-4 gap-y-2.5">
      <SearchInput
        value={values.q}
        onChange={onSearch}
        placeholder={t('filters.search')}
        aria-label={t('filters.search')}
        slashShortcut
        className="w-full sm:w-64"
      />
      <FilterChips<MonitorStatus>
        label={t('filters.status')}
        value={values.status}
        onChange={onStatus}
        options={MONITOR_STATUSES.map((s) => ({
          value: s,
          label: t(statusLabelKey('monitor', s)),
          icon: <StatusDot kind="monitor" status={s} size="sm" pulse={false} />,
          count: counts?.[s],
        }))}
      />
      <FilterChips<MonitorType>
        label={t('filters.type')}
        value={values.type}
        onChange={onType}
        allLabel={t('filters.allTypes')}
        options={MONITOR_TYPES.map((type) => ({ value: type, label: t(`types.${type}.short`) }))}
      />
      <ToolbarGroup className="w-full sm:w-60">
        <label htmlFor={assetId} className="sr-only">
          {t('filters.asset')}
        </label>
        <AssetPicker
          id={assetId}
          value={values.assetId}
          onChange={(id) => onAsset(id)}
          placeholder={t('filters.anyAsset')}
          className="w-full"
        />
      </ToolbarGroup>
    </Toolbar>
  )
}
