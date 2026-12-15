import { CircleAlert, Clock, Lock, Users } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Field } from '@/components/ui/Field'
import { Select } from '@/components/ui/Select'

import type { WizardDraft } from '../../lib/wizard'

import { MaxUsesPicker } from './MaxUsesPicker'
import { TargetSummary } from './TargetSummary'

export interface OptionsStepProps {
  draft: WizardDraft
  onChange: (patch: Partial<WizardDraft>) => void
  error: string | null
  /** Server error of the token creation (already localised). */
  serverError: string | null
}

const EXPIRY_PRESETS = [1, 6, 24, 72, 168, 720] as const

/** Step 2: how many hosts may use the token, and for how long. */
export function OptionsStep({ draft, onChange, error, serverError }: OptionsStepProps) {
  const { t } = useTranslation('agents')
  const usesError = error === 'agents:wizard.options.maxUsesRange' ? t(error) : undefined
  const bound = draft.mode === 'existing'
  return (
    <div className="flex flex-col gap-5">
      <TargetSummary draft={draft} />

      <Field
        label={
          <span className="flex items-center gap-1.5">
            <Users className="size-3.5 text-fg-subtle" aria-hidden />
            {t('wizard.options.maxUses')}
          </span>
        }
        description={
          bound
            ? undefined
            : draft.maxUses > 1
              ? t('wizard.options.maxUsesMass', { count: draft.maxUses })
              : t('wizard.options.maxUsesHelp')
        }
        error={usesError}
      >
        {bound ? (
          <p className="flex items-start gap-2 rounded-md border border-line-subtle bg-surface-2/40 px-3 py-2 text-sm text-fg-muted">
            <Lock className="mt-0.5 size-3.5 shrink-0 text-fg-subtle" aria-hidden />
            {t('wizard.options.singleUse', { asset: draft.asset?.name ?? '' })}
          </p>
        ) : (
          <MaxUsesPicker
            value={draft.maxUses}
            onChange={(maxUses) => onChange({ maxUses })}
            invalid={Boolean(usesError)}
          />
        )}
      </Field>

      <Field
        label={
          <span className="flex items-center gap-1.5">
            <Clock className="size-3.5 text-fg-subtle" aria-hidden />
            {t('wizard.options.expiry')}
          </span>
        }
        description={t('wizard.options.expiryHelp')}
      >
        <Select
          value={String(draft.expiresInHours)}
          onValueChange={(v) => onChange({ expiresInHours: Number(v) })}
          options={EXPIRY_PRESETS.map((h) => ({
            value: String(h),
            label:
              h < 24
                ? t('wizard.options.hours', { count: h })
                : t('wizard.options.days', { count: h / 24 }),
          }))}
          className="max-w-64"
        />
      </Field>

      {serverError ? <FormErrorBox message={serverError} /> : null}
    </div>
  )
}

/** Same look as FormError, which only works inside a <Form>. */
function FormErrorBox({ message }: { message: string }) {
  return (
    <div
      role="alert"
      className="flex items-start gap-2 rounded-md border border-down/30 bg-down-soft px-3 py-2 text-sm whitespace-pre-line text-fg"
    >
      <CircleAlert className="mt-0.5 size-4 shrink-0 text-down" aria-hidden />
      <span>{message}</span>
    </div>
  )
}
