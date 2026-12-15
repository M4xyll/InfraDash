import { useTranslation } from 'react-i18next'

import type { NotificationType } from '@/api/types'
import { Field } from '@/components/ui/Field'
import { RadioGroup } from '@/components/ui/RadioGroup'

import { CHANNEL_TYPES } from '../lib/channelTypes'

import { CHANNEL_ICONS } from '../lib/channelIcons'

export interface ChannelTypePickerProps {
  value: NotificationType
  onChange: (type: NotificationType) => void
}

/** Channel type tiles (create mode only: the type of a channel is fixed afterwards). */
export function ChannelTypePicker({ value, onChange }: ChannelTypePickerProps) {
  const { t } = useTranslation('notifications')
  return (
    <Field label={t('form.type')} required>
      <RadioGroup
        variant="cards"
        className="sm:grid-cols-2"
        value={value}
        onValueChange={onChange}
        options={CHANNEL_TYPES.map((type) => {
          const Icon = CHANNEL_ICONS[type]
          return {
            value: type,
            label: t(`types.${type}.name`),
            description: t(`types.${type}.description`),
            icon: <Icon />,
          }
        })}
      />
    </Field>
  )
}
