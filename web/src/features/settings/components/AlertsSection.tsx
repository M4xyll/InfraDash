import { BellRing } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { RangedNumberField } from './RangedNumberField'
import { SettingsSection } from './SettingsSection'

/** Usage thresholds that turn gauges amber. */
export function AlertsSection() {
  const { t } = useTranslation('settings')
  return (
    <SettingsSection
      id="alerts"
      icon={<BellRing />}
      title={t('sections.alerts.title')}
      description={t('sections.alerts.description')}
    >
      <div className="grid gap-5 md:grid-cols-2">
        <RangedNumberField
          setting="alerts.storage_warn_pct"
          label={t('fields.storageWarn.label')}
          unit="%"
          hint={t('fields.storageWarn.hint')}
        />
        <RangedNumberField
          setting="alerts.bandwidth_warn_pct"
          label={t('fields.bandwidthWarn.label')}
          unit="%"
          hint={t('fields.bandwidthWarn.hint')}
        />
      </div>
    </SettingsSection>
  )
}
