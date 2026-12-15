import { CircleAlert, CircleCheck } from 'lucide-react'
import { useId } from 'react'
import { useController, useFormContext } from 'react-hook-form'
import { useTranslation } from 'react-i18next'

import { fieldErrorMessage } from '@/components/forms/fieldError'
import { Field } from '@/components/ui/Field'
import { Input } from '@/components/ui/Input'
import { formatNumber } from '@/lib/format'

import {
  countAcceptedCodes,
  EXPECTED_STATUS_EXAMPLES,
  formatRange,
  parseExpectedStatus,
} from '../../lib/expectedStatus'
import { EXPECTED_STATUS_ERROR_KEYS, type MonitorFormValues } from '../../lib/monitorSchema'

/**
 * Expected HTTP status with inline syntax help: what the current value
 * accepts, and examples that fill the field in one click.
 */
export function ExpectedStatusField() {
  const { t } = useTranslation('monitoring')
  const { control } = useFormContext<MonitorFormValues>()
  const { field, fieldState } = useController({ name: 'expected_status', control })
  const { ref, ...bind } = field
  const helpId = useId()
  const parsed = parseExpectedStatus(bind.value)
  const ranges = parsed.ok ? parsed.ranges : []

  return (
    <Field
      label={t('form.expectedStatus')}
      description={t('form.expectedStatusHelp')}
      error={fieldErrorMessage(fieldState.error)}
      required
    >
      <Input
        ref={ref}
        name={bind.name}
        value={bind.value}
        onChange={bind.onChange}
        onBlur={bind.onBlur}
        mono
        spellCheck={false}
        autoComplete="off"
        placeholder="200-399"
        aria-describedby={helpId}
      />
      <div id={helpId} className="flex flex-col gap-2">
        {parsed.ok ? (
          <p className="flex items-start gap-1.5 text-xs text-fg-muted" aria-live="polite">
            <CircleCheck className="mt-0.5 size-3.5 shrink-0 text-up" aria-hidden />
            <span>
              {t('form.expectedStatusAccepts', {
                count: countAcceptedCodes(ranges),
                codes: ranges.map(formatRange).join(', '),
                formatted: formatNumber(countAcceptedCodes(ranges)),
              })}
            </span>
          </p>
        ) : !fieldState.error && parsed.error !== 'empty' ? (
          // Live, non-blocking hint while typing; the field error takes over on submit.
          <p className="flex items-start gap-1.5 text-xs text-fg-muted" aria-live="polite">
            <CircleAlert className="mt-0.5 size-3.5 shrink-0 text-degraded" aria-hidden />
            <span>
              {parsed.token ? (
                <>
                  <code className="font-mono text-fg">{parsed.token}</code>
                  {' · '}
                </>
              ) : null}
              {t(EXPECTED_STATUS_ERROR_KEYS[parsed.error])}
            </span>
          </p>
        ) : null}
        <div className="flex flex-wrap items-center gap-1.5">
          <span className="text-2xs text-fg-subtle">{t('form.examples')}</span>
          {EXPECTED_STATUS_EXAMPLES.map((example) => (
            <button
              key={example}
              type="button"
              onClick={() => bind.onChange(example)}
              aria-pressed={bind.value === example}
              className="h-5 rounded-xs border border-line bg-surface-2 px-1.5 font-mono text-2xs text-fg-muted transition-colors hover:border-line-strong hover:text-fg aria-pressed:border-accent-line aria-pressed:bg-accent-soft aria-pressed:text-fg"
            >
              {example}
            </button>
          ))}
        </div>
      </div>
    </Field>
  )
}
