import { Link2, Server, SquareStack } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { LocationPicker } from '@/components/forms/LocationPicker'
import { Field } from '@/components/ui/Field'
import { Input } from '@/components/ui/Input'
import { RadioGroup } from '@/components/ui/RadioGroup'

import type { TargetMode, WizardDraft } from '../../lib/wizard'

import { AgentlessAssetPicker } from './AgentlessAssetPicker'

export interface TargetStepProps {
  draft: WizardDraft
  onChange: (patch: Partial<WizardDraft>) => void
  /** i18n key of the blocking error, shown once the user tried to continue. */
  error: string | null
}

const MODES: { value: TargetMode; icon: typeof Server }[] = [
  { value: 'new_server', icon: Server },
  { value: 'new_vm', icon: SquareStack },
  { value: 'existing', icon: Link2 },
]

/** Step 1: what the agent will report as. */
export function TargetStep({ draft, onChange, error }: TargetStepProps) {
  const { t } = useTranslation('agents')
  const errorText = error ? t(error) : undefined
  return (
    <div className="flex flex-col gap-5">
      <Field label={t('wizard.target.question')}>
        <RadioGroup
          variant="cards"
          className="md:grid-cols-3"
          value={draft.mode}
          onValueChange={(mode) => onChange({ mode })}
          options={MODES.map(({ value, icon: Icon }) => ({
            value,
            label: t(`wizard.target.modes.${value}.label`),
            description: t(`wizard.target.modes.${value}.description`),
            icon: <Icon />,
          }))}
        />
      </Field>

      {draft.mode === 'new_vm' ? (
        <Field
          label={t('wizard.target.parent')}
          description={t('wizard.target.parentHelp')}
          error={draft.parent ? undefined : errorText}
          required
        >
          <AgentlessAssetPicker
            value={draft.parent}
            onChange={(parent) => onChange({ parent })}
            kinds={['server']}
            placeholder={t('wizard.target.parentPlaceholder')}
          />
        </Field>
      ) : null}

      {draft.mode === 'existing' ? (
        <Field
          label={t('wizard.target.asset')}
          description={t('wizard.target.assetHelp')}
          error={draft.asset ? undefined : errorText}
          required
        >
          <AgentlessAssetPicker
            value={draft.asset}
            onChange={(asset) => onChange({ asset })}
            kinds={['server', 'vm']}
            withoutAgent
            placeholder={t('wizard.target.assetPlaceholder')}
          />
        </Field>
      ) : null}

      <div className="grid gap-4 sm:grid-cols-2">
        {draft.mode !== 'existing' ? (
          <Field label={t('wizard.target.location')} description={t('wizard.target.locationHelp')}>
            <LocationPicker
              value={draft.locationId}
              onChange={(locationId) => onChange({ locationId })}
            />
          </Field>
        ) : null}
        <Field label={t('wizard.target.name')} description={t('wizard.target.nameHelp')}>
          <Input
            value={draft.name}
            maxLength={100}
            onChange={(e) => onChange({ name: e.target.value })}
            placeholder={t('wizard.target.namePlaceholder')}
            autoComplete="off"
          />
        </Field>
      </div>
    </div>
  )
}
