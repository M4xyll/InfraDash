import { useController, type FieldValues } from 'react-hook-form'

import { Field } from '@/components/ui/Field'

import { fieldErrorMessage } from './fieldError'
import { LocationPicker, type LocationPickerProps } from './LocationPicker'
import type { BaseFormFieldProps } from './types'

export type FormLocationPickerFieldProps<T extends FieldValues> = BaseFormFieldProps<T> &
  Pick<LocationPickerProps, 'selected' | 'placeholder' | 'clearable'>

/** Location selector bound to a form field holding a location id (`string | null`). */
export function FormLocationPickerField<T extends FieldValues>({
  name,
  control,
  label,
  description,
  required,
  disabled,
  className,
  ...props
}: FormLocationPickerFieldProps<T>) {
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
      <LocationPicker
        {...props}
        value={field.value ?? null}
        onChange={(id) => field.onChange(id)}
        onBlur={field.onBlur}
        disabled={disabled}
      />
    </Field>
  )
}
