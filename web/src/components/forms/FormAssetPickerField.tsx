import { useController, type FieldValues } from 'react-hook-form'

import { Field } from '@/components/ui/Field'

import { AssetPicker, type AssetPickerProps } from './AssetPicker'
import { fieldErrorMessage } from './fieldError'
import type { BaseFormFieldProps } from './types'

export type FormAssetPickerFieldProps<T extends FieldValues> = BaseFormFieldProps<T> &
  Pick<AssetPickerProps, 'kind' | 'kinds' | 'excludeId' | 'selected' | 'placeholder' | 'clearable'>

/** Asset selector bound to a form field holding an asset id (`string | null`). */
export function FormAssetPickerField<T extends FieldValues>({
  name,
  control,
  label,
  description,
  required,
  disabled,
  className,
  ...props
}: FormAssetPickerFieldProps<T>) {
  const { field, fieldState } = useController({ name, control })
  return (
    <Field
      label={label}
      description={description}
      error={fieldErrorMessage(fieldState.error)}
      required={required}
      disabled={disabled}
      className={className}
    >
      <AssetPicker
        {...props}
        value={field.value ?? null}
        onChange={(id) => field.onChange(id)}
        onBlur={field.onBlur}
        disabled={disabled}
      />
    </Field>
  )
}
