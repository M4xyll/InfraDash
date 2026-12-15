import { useId } from 'react'
import { useTranslation } from 'react-i18next'

import { AssetPicker } from '@/components/forms/AssetPicker'
import { Toolbar } from '@/components/ui/Toolbar'

import type { DayRange } from '../../lib/dateRange'
import { DateRangeFilter } from './DateRangeFilter'
import { MonitorPicker } from './MonitorPicker'

export interface EventsFiltersProps {
  assetId: string | null
  monitorId: string | null
  range: DayRange
  onAsset: (id: string | null) => void
  onMonitor: (id: string | null) => void
  onRange: (range: DayRange) => void
}

/** Asset, monitor and date filters of the status history. */
export function EventsFilters({
  assetId,
  monitorId,
  range,
  onAsset,
  onMonitor,
  onRange,
}: EventsFiltersProps) {
  const { t } = useTranslation('monitoring')
  const assetFieldId = useId()
  const monitorFieldId = useId()
  return (
    <Toolbar aria-label={t('filters.label')} className="gap-x-3 gap-y-2.5">
      <div className="w-full sm:w-56">
        <label htmlFor={assetFieldId} className="sr-only">
          {t('filters.asset')}
        </label>
        <AssetPicker
          id={assetFieldId}
          value={assetId}
          onChange={(id) => onAsset(id)}
          placeholder={t('filters.anyAsset')}
          className="w-full"
        />
      </div>
      <div className="w-full sm:w-56">
        <label htmlFor={monitorFieldId} className="sr-only">
          {t('filters.monitor')}
        </label>
        <MonitorPicker
          id={monitorFieldId}
          value={monitorId}
          onChange={onMonitor}
          className="w-full"
        />
      </div>
      <DateRangeFilter value={range} onChange={onRange} />
    </Toolbar>
  )
}
