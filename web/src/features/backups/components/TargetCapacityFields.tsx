import { Bot, PencilLine } from 'lucide-react'
import { useController, useFormContext, useWatch } from 'react-hook-form'
import { useTranslation } from 'react-i18next'

import type { AssetRef } from '@/api/types'
import { AssetPicker } from '@/components/forms/AssetPicker'
import { fieldErrorMessage } from '@/components/forms/fieldError'
import { FormByteSizeField } from '@/components/forms/FormByteSizeField'
import { FormRadioGroupField } from '@/components/forms/FormRadioGroupField'
import type { ByteUnit } from '@/components/forms/byteUnits'
import { Field } from '@/components/ui/Field'

import type { TargetFormInput } from '../lib/backupSchemas'
import { MountpointField } from './MountpointField'

const UNITS: readonly ByteUnit[] = ['GiB', 'TiB', 'PiB']

export interface TargetCapacityFieldsProps {
  /** Asset of the edited target, so the picker shows its name without a lookup. */
  selectedAsset: AssetRef | null
}

/**
 * Where the capacity comes from: typed by hand, or read by an agent from a
 * filesystem of an inventoried asset (asset first, then one of its mountpoints).
 */
export function TargetCapacityFields({ selectedAsset }: TargetCapacityFieldsProps) {
  const { t } = useTranslation('backups')
  const source = useWatch<TargetFormInput, 'capacity_source'>({ name: 'capacity_source' })

  return (
    <>
      <FormRadioGroupField<TargetFormInput, 'manual' | 'agent'>
        name="capacity_source"
        label={t('targetForm.capacitySource')}
        variant="cards"
        orientation="horizontal"
        options={[
          {
            value: 'manual',
            icon: <PencilLine aria-hidden />,
            label: t('capacitySource.manual'),
            description: t('targetForm.manualHint'),
          },
          {
            value: 'agent',
            icon: <Bot aria-hidden />,
            label: t('capacitySource.agent'),
            description: t('targetForm.agentHint'),
          },
        ]}
      />
      {source === 'agent' ? (
        <div className="grid gap-4 sm:grid-cols-2">
          <AgentAssetField selectedAsset={selectedAsset} />
          <MountpointField />
        </div>
      ) : (
        <div className="grid gap-4 sm:grid-cols-2">
          <FormByteSizeField<TargetFormInput>
            name="total_bytes"
            label={t('targetForm.total')}
            required
            units={UNITS}
          />
          <FormByteSizeField<TargetFormInput>
            name="used_bytes"
            label={t('targetForm.used')}
            description={t('targetForm.usedHint')}
            units={UNITS}
          />
        </div>
      )}
    </>
  )
}

/** Asset picker that also forgets the mountpoint, which belonged to the previous asset. */
function AgentAssetField({ selectedAsset }: { selectedAsset: AssetRef | null }) {
  const { t } = useTranslation('backups')
  const { setValue } = useFormContext<TargetFormInput>()
  const { field, fieldState } = useController<TargetFormInput, 'asset_id'>({ name: 'asset_id' })
  return (
    <Field
      label={t('targetForm.agentAsset')}
      description={t('targetForm.agentAssetHint')}
      error={fieldErrorMessage(fieldState.error)}
      required
    >
      <AssetPicker
        value={field.value ?? null}
        selected={selectedAsset}
        onBlur={field.onBlur}
        onChange={(id) => {
          if (id === field.value) return
          field.onChange(id)
          setValue('mountpoint', '', { shouldDirty: true })
        }}
      />
    </Field>
  )
}
