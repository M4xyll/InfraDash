import { ArrowLeft, Rocket } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import type { UseFormReturn } from 'react-hook-form'

import { Form } from '@/components/forms/Form'
import { FormError } from '@/components/forms/FormError'
import { FormRadioGroupField } from '@/components/forms/FormRadioGroupField'
import { FormTextField } from '@/components/forms/FormTextField'
import { SubmitButton } from '@/components/forms/SubmitButton'
import { Button } from '@/components/ui/Button'

import type { SetupInstanceValues } from '../schemas'

export interface InstanceStepProps {
  form: UseFormReturn<SetupInstanceValues, unknown, SetupInstanceValues>
  /** Creates the instance; throw to surface errors. */
  onSubmit: (values: SetupInstanceValues) => Promise<void>
  onBack: () => void
  /** Account summary shown before submitting. */
  summary: { name: string; email: string }
}

/** Step 3: instance name and language, then create everything. */
export function InstanceStep({ form, onSubmit, onBack, summary }: InstanceStepProps) {
  const { t } = useTranslation()
  return (
    <Form form={form} onSubmit={onSubmit}>
      <FormError />
      <FormTextField
        control={form.control}
        name="instance_name"
        label={t('auth:setup.instance.name')}
        description={t('auth:setup.instance.nameHint')}
        placeholder={t('auth:setup.instance.namePlaceholder')}
        maxLength={64}
        required
      />
      <FormRadioGroupField
        control={form.control}
        name="locale"
        label={t('auth:setup.instance.language')}
        variant="cards"
        orientation="horizontal"
        options={[
          { value: 'en', label: 'English', description: t('auth:setup.instance.languageEn') },
          { value: 'fr', label: 'Français', description: t('auth:setup.instance.languageFr') },
        ]}
      />
      <div className="flex items-center gap-3 rounded-lg border border-line-subtle bg-surface-2/50 px-4 py-3 text-sm">
        <div className="min-w-0 flex-1">
          <p className="text-xs text-fg-subtle">{t('auth:setup.instance.adminSummary')}</p>
          <p className="truncate font-medium text-fg">{summary.name}</p>
          <p className="truncate text-fg-subtle">{summary.email}</p>
        </div>
        <span className="shrink-0 rounded-xs border border-accent-line bg-accent-soft px-1.5 py-0.5 text-2xs font-medium text-accent-ink">
          {t('auth:setup.instance.adminRole')}
        </span>
      </div>
      <div className="mt-1 flex gap-2">
        <Button type="button" size="lg" variant="ghost" icon={<ArrowLeft />} onClick={onBack}>
          {t('common:actions.back')}
        </Button>
        <SubmitButton size="lg" icon={<Rocket />} className="flex-1">
          {t('auth:setup.instance.submit')}
        </SubmitButton>
      </div>
    </Form>
  )
}
