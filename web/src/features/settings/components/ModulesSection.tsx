import { Blocks, DatabaseBackup, ShieldCheck, Zap, type LucideIcon } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { useController, useFormContext } from 'react-hook-form'

import { Switch } from '@/components/ui/Switch'
import type { Feature } from '@/lib/features'

import type { SettingsFormInput } from '../lib/schema'
import { SettingsSection } from './SettingsSection'

const MODULES: { feature: Feature; icon: LucideIcon }[] = [
  { feature: 'backups', icon: DatabaseBackup },
  { feature: 'ddos', icon: ShieldCheck },
  { feature: 'energy', icon: Zap },
]

/**
 * Optional modules. Switching one off only hides it (pages, widgets, API,
 * background work): its data and configuration stay, ready for when it is
 * switched back on — which is why no confirmation is asked.
 */
export function ModulesSection({ readOnly }: { readOnly: boolean }) {
  const { t } = useTranslation('settings')
  return (
    <SettingsSection
      id="modules"
      icon={<Blocks />}
      title={t('sections.modules.title')}
      description={t('sections.modules.description')}
    >
      <ul className="flex flex-col divide-y divide-line-subtle">
        {MODULES.map(({ feature, icon }) => (
          <li key={feature} className="py-3 first:pt-0 last:pb-0">
            <ModuleSwitch feature={feature} icon={icon} readOnly={readOnly} />
          </li>
        ))}
      </ul>
      <p className="text-xs text-fg-subtle">{t('sections.modules.note')}</p>
    </SettingsSection>
  )
}

function ModuleSwitch({
  feature,
  icon: Icon,
  readOnly,
}: {
  feature: Feature
  icon: LucideIcon
  readOnly: boolean
}) {
  const { t } = useTranslation('settings')
  const { control } = useFormContext<SettingsFormInput>()
  const { field } = useController({ control, name: `features.${feature}` })
  const { ref, value, onChange, onBlur, name } = field
  return (
    <Switch
      ref={ref}
      name={name}
      checked={Boolean(value)}
      disabled={readOnly}
      onBlur={onBlur}
      onCheckedChange={onChange}
      label={
        <span className="flex items-center gap-2 font-medium">
          <Icon aria-hidden className="size-4 text-fg-subtle" />
          {t(`modules.${feature}.label`)}
        </span>
      }
      description={t(`modules.${feature}.hint`)}
    />
  )
}
