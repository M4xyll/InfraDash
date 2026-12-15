import { useFormContext, useWatch } from 'react-hook-form'
import { useTranslation } from 'react-i18next'

import { FormByteSizeField } from '@/components/forms/FormByteSizeField'
import { FormNumberField } from '@/components/forms/FormNumberField'
import { FormTextField } from '@/components/forms/FormTextField'

import type { AssetFormInput } from '../../lib/assetSchema'
import { HYPERVISORS } from '../../lib/kinds'

import { FormSection } from './FormSection'
import type { FieldLock } from './fieldLock'
import { OptionalSelectField } from './OptionalSelectField'

/** CPU, memory, disk, OS and kind-specific runtime fields (hypervisor, image). */
export function HardwareSection({ lock }: { lock: FieldLock }) {
  const { t } = useTranslation('inventory')
  const { control } = useFormContext<AssetFormInput>()
  const kind = useWatch({ control, name: 'kind' })
  const field = (name: string) => ({ disabled: lock.locked(name), description: lock.hint(name) })
  return (
    <FormSection title={t('form.sections.hardware')}>
      <FormNumberField<AssetFormInput>
        name="cpu_cores"
        label={t('form.cpuCores')}
        min={0}
        suffix={t('form.coresUnit')}
        {...field('cpu_cores')}
      />
      <FormTextField<AssetFormInput>
        name="cpu_model"
        label={t('form.cpuModel')}
        autoComplete="off"
        placeholder={t('form.placeholders.cpuModel')}
        {...field('cpu_model')}
      />
      <FormByteSizeField<AssetFormInput>
        name="memory_bytes"
        label={t('form.memory')}
        units={['MiB', 'GiB', 'TiB']}
        {...field('memory_bytes')}
      />
      <FormByteSizeField<AssetFormInput>
        name="disk_bytes"
        label={t('form.disk')}
        units={['GiB', 'TiB']}
        {...field('disk_bytes')}
      />
      <FormTextField<AssetFormInput>
        name="os"
        label={t('form.os')}
        autoComplete="off"
        placeholder={t('form.placeholders.os')}
        {...field('os')}
      />
      {kind === 'server' ? (
        <OptionalSelectField
          name="hypervisor"
          label={t('form.hypervisor')}
          noneLabel={t('form.none')}
          options={HYPERVISORS.map((h) => ({ value: h, label: t(`hypervisors.${h}`) }))}
          disabled={lock.locked('hypervisor')}
          description={lock.hint('hypervisor')}
        />
      ) : null}
      {kind === 'container' ? (
        <FormTextField<AssetFormInput>
          name="image"
          label={t('form.image')}
          mono
          autoComplete="off"
          spellCheck={false}
          placeholder={t('form.placeholders.image')}
          className="sm:col-span-2"
          {...field('image')}
        />
      ) : null}
    </FormSection>
  )
}
