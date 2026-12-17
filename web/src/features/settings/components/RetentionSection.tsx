import { Archive } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { useFormContext, useWatch } from 'react-hook-form'

import { formatDuration } from '@/lib/format'

import type { SettingsFormInput } from '../lib/schema'
import { RangedNumberField } from './RangedNumberField'
import { SettingsSection } from './SettingsSection'

/** "≈ 2d" for a whole number of hours or days; nothing for invalid input. */
function approx(value: unknown, secondsPerUnit: number): string | undefined {
  return typeof value === 'number' && Number.isFinite(value) && value > 0
    ? formatDuration(value * secondsPerUnit, { parts: 2 })
    : undefined
}

/**
 * How long raw metrics, rollups, monitor results and audit entries are kept,
 * plus hourly energy while the energy module is on.
 */
export function RetentionSection() {
  const { t } = useTranslation('settings')
  const { control } = useFormContext<SettingsFormInput>()
  const [rawHours, rollupDays, monitorDays, auditDays, energyDays, energyOn] = useWatch({
    control,
    name: [
      'metrics.raw_retention_hours',
      'metrics.rollup_retention_days',
      'monitoring.results_retention_days',
      'audit.retention_days',
      'energy.hourly_retention_days',
      'features.energy',
    ],
  })
  const hint = (value: string | undefined) => (value ? t('keptFor', { value }) : undefined)
  return (
    <SettingsSection
      id="retention"
      icon={<Archive />}
      title={t('sections.retention.title')}
      description={t('sections.retention.description')}
    >
      <div className="grid gap-5 md:grid-cols-2">
        <RangedNumberField
          setting="metrics.raw_retention_hours"
          label={t('fields.rawRetention.label')}
          unit={t('units.hours')}
          hint={hint(approx(rawHours, 3_600))}
        />
        <RangedNumberField
          setting="metrics.rollup_retention_days"
          label={t('fields.rollupRetention.label')}
          unit={t('units.days')}
          hint={hint(approx(rollupDays, 86_400))}
        />
        <RangedNumberField
          setting="monitoring.results_retention_days"
          label={t('fields.monitorRetention.label')}
          unit={t('units.days')}
          hint={hint(approx(monitorDays, 86_400))}
        />
        <RangedNumberField
          setting="audit.retention_days"
          label={t('fields.auditRetention.label')}
          unit={t('units.days')}
          hint={hint(approx(auditDays, 86_400))}
        />
        {energyOn ? (
          <RangedNumberField
            setting="energy.hourly_retention_days"
            label={t('fields.energyRetention.label')}
            unit={t('units.days')}
            hint={hint(approx(energyDays, 86_400))}
          />
        ) : null}
      </div>
      <p className="text-xs text-fg-subtle">{t('sections.retention.note')}</p>
    </SettingsSection>
  )
}
