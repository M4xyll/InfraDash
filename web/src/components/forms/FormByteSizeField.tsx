import { useController, type FieldValues } from 'react-hook-form'

import { Field } from '@/components/ui/Field'

import { ByteSizeInput, type ByteSizeInputProps } from './ByteSizeInput'
import { fieldErrorMessage } from './fieldError'
import type { BaseFormFieldProps } from './types'

export type FormByteSizeFieldProps<T extends FieldValues> = BaseFormFieldProps<T> &
  Pick<ByteSizeInputProps, 'units' | 'placeholder'>

/** Capacity (bytes) bound to a form field holding `number | null`. */
export function FormByteSizeField<T extends FieldValues>({
  name,
  control,
  label,
  description,
  required,
  disabled,
  className,
  units,
  placeholder,
}: FormByteSizeFieldProps<T>) {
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
      <ByteSizeInput
        value={field.value}
        onChange={field.onChange}
        onBlur={field.onBlur}
        units={units}
        placeholder={placeholder}
        disabled={disabled}
      />
    </Field>
  )
}
