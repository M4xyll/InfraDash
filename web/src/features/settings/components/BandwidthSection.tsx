import { Gauge } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { useFormContext, useWatch } from 'react-hook-form'

import { formatMbps } from '@/lib/format'

import type { SettingsFormInput } from '../lib/schema'
import { RangedNumberField } from './RangedNumberField'
import { SettingsSection } from './SettingsSection'

/** Total uplink capacity used by the bandwidth gauges. */
export function BandwidthSection() {
  const { t } = useTranslation('settings')
  const { control } = useFormContext<SettingsFormInput>()
  const capacity = useWatch({ control, name: 'bandwidth.total_capacity_mbps' })
  const valid = typeof capacity === 'number' && Number.isFinite(capacity) && capacity >= 0
  return (
    <SettingsSection
      id="bandwidth"
      icon={<Gauge />}
      title={t('sections.bandwidth.title')}
      description={t('sections.bandwidth.description')}
    >
      <RangedNumberField
        setting="bandwidth.total_capacity_mbps"
        label={t('fields.capacity.label')}
        unit={t('units.mbps')}
        hint={
          valid
            ? capacity === 0
              ? t('fields.capacity.auto')
              : t('fields.capacity.equals', { value: formatMbps(capacity) })
            : undefined
        }
      />
    </SettingsSection>
  )
}
