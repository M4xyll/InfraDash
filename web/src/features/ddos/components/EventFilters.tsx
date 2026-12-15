import { useId } from 'react'
import { useTranslation } from 'react-i18next'

import type { DDoSEventStatus, DDoSSummary } from '@/api/types'
import { FilterChips } from '@/components/data/FilterChips'
import { SearchInput } from '@/components/data/SearchInput'
import { StatusDot } from '@/components/data/StatusDot'
import { AssetPicker } from '@/components/forms/AssetPicker'
import { Select } from '@/components/ui/Select'
import { Toolbar } from '@/components/ui/Toolbar'
import { DateRangeFilter } from '@/features/monitoring/components/events/DateRangeFilter'
import type { DayRange } from '@/features/monitoring/lib/dateRange'

const ALL = 'all'
const STATUSES: readonly DDoSEventStatus[] = ['active', 'ended']

export interface EventFilterValues {
  status: DDoSEventStatus | null
  ip: string
  assetId: string | null
  integrationId: string | null
  range: DayRange
}

export interface EventFiltersProps {
  values: EventFilterValues
  providers: DDoSSummary['providers']
  onStatus: (status: DDoSEventStatus | null) => void
  onIp: (ip: string) => void
  onAsset: (id: string | null) => void
  onIntegration: (id: string | null) => void
  onRange: (range: DayRange) => void
}

/** Status, IP, asset, provider and date filters of the events table (URL-backed). */
export function EventFilters({
  values,
  providers,
  onStatus,
  onIp,
  onAsset,
  onIntegration,
  onRange,
}: EventFiltersProps) {
  const { t } = useTranslation('ddos')
  const assetId = useId()
  return (
    <Toolbar aria-label={t('filters.label')} className="gap-x-3 gap-y-2.5">
      <FilterChips<DDoSEventStatus>
        label={t('filters.status')}
        value={values.status}
        onChange={onStatus}
        options={STATUSES.map((s) => ({
          value: s,
          label: t(`common:status.ddos.${s}`),
          icon: <StatusDot kind="ddos" status={s} size="sm" pulse={false} />,
        }))}
      />
      <SearchInput
        value={values.ip}
        onChange={onIp}
        placeholder={t('filters.ip')}
        aria-label={t('filters.ip')}
        className="w-full font-mono sm:w-48"
      />
      <div className="w-full sm:w-52">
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
      </div>
      {providers.length > 1 ? (
        <Select
          size="sm"
          aria-label={t('filters.provider')}
          value={values.integrationId ?? ALL}
          onValueChange={(v) => onIntegration(v === ALL ? null : v)}
          options={[
            { value: ALL, label: t('filters.anyProvider') },
            ...providers.map((p) => ({ value: p.id, label: p.name })),
          ]}
          className="w-full sm:w-48"
        />
      ) : null}
      <DateRangeFilter value={values.range} onChange={onRange} />
    </Toolbar>
  )
}
