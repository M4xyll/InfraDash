import { useController, type FieldValues } from 'react-hook-form'

import { Field } from '@/components/ui/Field'
import { Input, type InputProps } from '@/components/ui/Input'

import { fieldErrorMessage } from './fieldError'
import type { BaseFormFieldProps } from './types'

export type FormTextFieldProps<T extends FieldValues> = BaseFormFieldProps<T> &
  Omit<InputProps, 'name' | 'value' | 'onChange' | 'onBlur' | 'defaultValue'>

/** Text input bound to a form field (string values). */
export function FormTextField<T extends FieldValues>({
  name,
  control,
  label,
  description,
  required,
  disabled,
  className,
  ...inputProps
}: FormTextFieldProps<T>) {
  const { field, fieldState } = useController({ name, control })
  const { ref, ...bind } = field
  return (
    <Field
      label={label}
      description={description}
      error={fieldErrorMessage(fieldState.error)}
      required={required}
      disabled={disabled}
      className={className}
    >
      <Input
        {...inputProps}
        ref={ref}
        name={bind.name}
        value={bind.value ?? ''}
        onChange={bind.onChange}
        onBlur={bind.onBlur}
      />
    </Field>
  )
}
