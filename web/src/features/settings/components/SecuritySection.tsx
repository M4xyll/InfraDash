import { ShieldCheck } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useController, useFormContext, useWatch } from 'react-hook-form'

import { Switch } from '@/components/ui/Switch'
import { useMe } from '@/features/auth/api'
import { formatDuration } from '@/lib/format'

import type { SettingsFormInput } from '../lib/schema'
import { RangedNumberField } from './RangedNumberField'
import { Require2faDialog } from './Require2faDialog'
import { SettingsSection } from './SettingsSection'

function duration(value: unknown, secondsPerUnit: number): string | undefined {
  return typeof value === 'number' && Number.isFinite(value) && value > 0
    ? formatDuration(value * secondsPerUnit)
    : undefined
}

/** Session lifetimes and the instance-wide two-factor requirement. */
export function SecuritySection({ readOnly }: { readOnly: boolean }) {
  const { t } = useTranslation('settings')
  const { control } = useFormContext<SettingsFormInput>()
  const { data: me } = useMe()
  const [idle, max] = useWatch({
    control,
    name: ['security.session_idle_minutes', 'security.session_max_hours'],
  })
  const { field } = useController({ control, name: 'security.require_2fa' })
  const { ref, ...require2fa } = field
  const [confirming, setConfirming] = useState(false)
  const idleText = duration(idle, 60)
  const maxText = duration(max, 3_600)

  return (
    <SettingsSection
      id="security"
      icon={<ShieldCheck />}
      title={t('sections.security.title')}
      description={t('sections.security.description')}
    >
      <div className="grid gap-5 md:grid-cols-2">
        <RangedNumberField
          setting="security.session_idle_minutes"
          label={t('fields.sessionIdle.label')}
          unit={t('units.minutes')}
          hint={idleText ? t('fields.sessionIdle.hint', { value: idleText }) : undefined}
        />
        <RangedNumberField
          setting="security.session_max_hours"
          label={t('fields.sessionMax.label')}
          unit={t('units.hours')}
          hint={maxText ? t('fields.sessionMax.hint', { value: maxText }) : undefined}
        />
      </div>
      <p className="-mt-2 text-xs text-fg-subtle">{t('fields.sessionNote')}</p>
      <div className="rounded-lg border border-line bg-surface-2/40 px-3.5 py-3">
        <Switch
          ref={ref}
          name={require2fa.name}
          checked={Boolean(require2fa.value)}
          disabled={readOnly}
          onBlur={require2fa.onBlur}
          onCheckedChange={(on) => {
            // Turning enforcement on locks out unenrolled users until they set it up: confirm first.
            if (on) setConfirming(true)
            else require2fa.onChange(false)
          }}
          label={<span className="font-medium">{t('fields.require2fa.label')}</span>}
          description={t('fields.require2fa.hint')}
        />
      </div>
      <Require2faDialog
        open={confirming}
        onOpenChange={setConfirming}
        selfEnrolled={me?.user.totp_enabled ?? true}
        onConfirm={() => require2fa.onChange(true)}
      />
    </SettingsSection>
  )
}
