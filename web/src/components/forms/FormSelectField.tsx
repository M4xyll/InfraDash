import { useController, type FieldValues } from 'react-hook-form'

import { Field } from '@/components/ui/Field'
import { Select, type SelectOption } from '@/components/ui/Select'

import { fieldErrorMessage } from './fieldError'
import type { BaseFormFieldProps } from './types'

export interface FormSelectFieldProps<
  T extends FieldValues,
  V extends string = string,
> extends BaseFormFieldProps<T> {
  options: readonly SelectOption<V>[]
  placeholder?: string
}

/** Select bound to a form field holding a string value. */
export function FormSelectField<T extends FieldValues, V extends string = string>({
  name,
  control,
  label,
  description,
  required,
  disabled,
  className,
  options,
  placeholder,
}: FormSelectFieldProps<T, V>) {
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
      <Select<V>
        name={field.name}
        value={field.value ?? undefined}
        onValueChange={field.onChange}
        onBlur={field.onBlur}
        options={options}
        placeholder={placeholder}
      />
    </Field>
  )
}
