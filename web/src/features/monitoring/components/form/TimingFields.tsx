import { Timer } from 'lucide-react'
import { useFormContext, useWatch } from 'react-hook-form'
import { useTranslation } from 'react-i18next'

import { FormNumberField } from '@/components/forms/FormNumberField'
import { formatDuration } from '@/lib/format'

import { MONITOR_LIMITS, type MonitorFormValues } from '../../lib/monitorSchema'
import { FormSection } from './FormSection'

const valid = (n: number | null | undefined): n is number =>
  typeof n === 'number' && Number.isFinite(n) && n > 0

/** Interval, timeout and failure threshold, with what they mean in practice. */
export function TimingFields() {
  const { t } = useTranslation('monitoring')
  const { control } = useFormContext<MonitorFormValues>()
  const [interval, threshold] = useWatch({
    control,
    name: ['interval_seconds', 'failure_threshold'],
  })
  return (
    <FormSection title={t('form.sections.timing')}>
      <div className="grid gap-4 sm:grid-cols-3">
        <FormNumberField<MonitorFormValues>
          name="interval_seconds"
          label={t('form.interval')}
          description={t('form.intervalHelp', {
            min: MONITOR_LIMITS.interval.min,
          })}
          min={MONITOR_LIMITS.interval.min}
          max={MONITOR_LIMITS.interval.max}
          suffix={<span className="text-xs">{t('form.unitSeconds')}</span>}
          required
        />
        <FormNumberField<MonitorFormValues>
          name="timeout_ms"
          label={t('form.timeout')}
          description={t('form.timeoutHelp')}
          min={MONITOR_LIMITS.timeout.min}
          max={MONITOR_LIMITS.timeout.max}
          suffix={<span className="text-xs">ms</span>}
          required
        />
        <FormNumberField<MonitorFormValues>
          name="failure_threshold"
          label={t('form.threshold')}
          description={t('form.thresholdHelp', {
            min: MONITOR_LIMITS.threshold.min,
            max: MONITOR_LIMITS.threshold.max,
          })}
          min={MONITOR_LIMITS.threshold.min}
          max={MONITOR_LIMITS.threshold.max}
          required
        />
      </div>
      {valid(interval) && valid(threshold) ? (
        <p className="flex items-start gap-2 rounded-md border border-line-subtle bg-surface-2/60 px-3 py-2 text-xs text-fg-muted">
          <Timer className="mt-px size-3.5 shrink-0 text-fg-subtle" aria-hidden />
          <span>
            {t('form.detection', {
              count: threshold,
              interval: formatDuration(interval),
              duration: formatDuration(interval * threshold),
            })}
          </span>
        </p>
      ) : null}
    </FormSection>
  )
}
