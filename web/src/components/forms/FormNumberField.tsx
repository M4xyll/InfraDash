import { useController, type FieldValues } from 'react-hook-form'

import { Field } from '@/components/ui/Field'

import { fieldErrorMessage } from './fieldError'
import { NumberInput, type NumberInputProps } from './NumberInput'
import type { BaseFormFieldProps } from './types'

export type FormNumberFieldProps<T extends FieldValues> = BaseFormFieldProps<T> &
  Omit<NumberInputProps, 'name' | 'value' | 'onChange' | 'onBlur'>

/**
 * Number input bound to a form field holding `number | null`. Invalid text
 * yields NaN so the zod schema (z.number()) reports it.
 */
export function FormNumberField<T extends FieldValues>({
  name,
  control,
  label,
  description,
  required,
  disabled,
  className,
  ...inputProps
}: FormNumberFieldProps<T>) {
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
      <NumberInput
        {...inputProps}
        ref={ref}
        name={bind.name}
        value={bind.value}
        onChange={bind.onChange}
        onBlur={bind.onBlur}
      />
    </Field>
  )
}
