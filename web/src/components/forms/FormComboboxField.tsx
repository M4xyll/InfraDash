import { useController, type FieldValues } from 'react-hook-form'

import { Combobox, type ComboboxProps } from '@/components/ui/Combobox'
import { Field } from '@/components/ui/Field'

import { fieldErrorMessage } from './fieldError'
import type { BaseFormFieldProps } from './types'

export type FormComboboxFieldProps<T extends FieldValues> = BaseFormFieldProps<T> &
  Omit<ComboboxProps, 'value' | 'onChange' | 'onBlur' | 'id'>

/** Searchable select bound to a form field holding `string | null`. */
export function FormComboboxField<T extends FieldValues>({
  name,
  control,
  label,
  description,
  required,
  disabled,
  className,
  ...props
}: FormComboboxFieldProps<T>) {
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
      <Combobox
        {...props}
        value={field.value ?? null}
        onChange={(v) => field.onChange(v)}
        onBlur={field.onBlur}
      />
    </Field>
  )
}
