import { useController, useFormContext } from 'react-hook-form'
import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import type { AssetKind, AssetRef } from '@/api/types'
import { AssetPicker } from '@/components/forms/AssetPicker'
import { fieldErrorMessage } from '@/components/forms/fieldError'
import { Field } from '@/components/ui/Field'

import type { AssetFormInput } from '../../lib/assetSchema'
import { PARENT_KINDS } from '../../lib/kinds'

export interface ParentPickerFieldProps {
  /** Kind of the asset being edited (vm: servers, optional; container: servers or VMs, required). */
  kind: Exclude<AssetKind, 'server'>
  /** Known label of the current parent. */
  selected?: AssetRef | null
  /** The asset itself (never its own parent). */
  excludeId?: string
  description?: ReactNode
  disabled?: boolean
}

/**
 * Host picker. Also records the picked host's kind (`parent_kind`) so the
 * schema can enforce the kind rules before the server does.
 */
export function ParentPickerField({
  kind,
  selected,
  excludeId,
  description,
  disabled,
}: ParentPickerFieldProps) {
  const { t } = useTranslation('inventory')
  const { control, setValue } = useFormContext<AssetFormInput>()
  const { field, fieldState } = useController({ control, name: 'parent_id' })
  return (
    <Field
      label={t(`form.parent.${kind}`)}
      description={description}
      error={fieldErrorMessage(fieldState.error)}
      required={kind === 'container'}
      disabled={disabled}
      className="sm:col-span-2"
    >
      <AssetPicker
        value={field.value}
        onChange={(id, asset) => {
          field.onChange(id)
          setValue('parent_kind', asset?.kind ?? null)
        }}
        onBlur={field.onBlur}
        kind={kind === 'vm' ? 'server' : undefined}
        kinds={PARENT_KINDS[kind]}
        excludeId={excludeId}
        selected={selected?.id === field.value ? selected : null}
        placeholder={t(`form.parent.placeholder.${kind}`)}
        clearable={kind === 'vm'}
        disabled={disabled}
      />
    </Field>
  )
}
