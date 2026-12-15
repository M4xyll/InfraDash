import { Globe2, Link2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { useFormContext, useWatch } from 'react-hook-form'

import { FormTextField } from '@/components/forms/FormTextField'

import { SETTINGS_LIMITS, type SettingsFormInput } from '../lib/schema'
import { SettingsSection } from './SettingsSection'

/** Instance name and public URL. */
export function GeneralSection({ readOnly }: { readOnly: boolean }) {
  const { t } = useTranslation('settings')
  const { control, setValue } = useFormContext<SettingsFormInput>()
  const publicUrl = useWatch({ control, name: 'instance.public_url' })
  const origin = window.location.origin
  return (
    <SettingsSection
      id="general"
      icon={<Globe2 />}
      title={t('sections.general.title')}
      description={t('sections.general.description')}
    >
      <FormTextField<SettingsFormInput>
        name="instance.name"
        label={t('fields.instanceName.label')}
        description={t('fields.instanceName.hint')}
        maxLength={SETTINGS_LIMITS.instanceName}
        autoComplete="off"
        required
      />
      <div className="flex flex-col gap-1.5">
        <FormTextField<SettingsFormInput>
          name="instance.public_url"
          label={t('fields.publicUrl.label')}
          description={
            publicUrl ? t('fields.publicUrl.hint') : t('fields.publicUrl.hintEmpty', { origin })
          }
          placeholder={origin}
          maxLength={SETTINGS_LIMITS.publicUrl}
          inputMode="url"
          spellCheck={false}
          autoComplete="off"
          prefix={<Link2 />}
          mono
        />
        {!readOnly && publicUrl !== origin ? (
          <button
            type="button"
            onClick={() =>
              setValue('instance.public_url', origin, {
                shouldDirty: true,
                shouldTouch: true,
                shouldValidate: true,
              })
            }
            className="w-fit rounded-xs text-xs font-medium text-accent-ink transition-colors hover:text-fg"
          >
            {t('fields.publicUrl.useCurrent', { origin })}
          </button>
        ) : null}
      </div>
    </SettingsSection>
  )
}
