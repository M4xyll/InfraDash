import { useController, type FieldValues } from 'react-hook-form'

import { Field } from '@/components/ui/Field'
import { RadioGroup, type RadioOption } from '@/components/ui/RadioGroup'

import { fieldErrorMessage } from './fieldError'
import type { BaseFormFieldProps } from './types'

export interface FormRadioGroupFieldProps<
  T extends FieldValues,
  V extends string = string,
> extends BaseFormFieldProps<T> {
  options: readonly RadioOption<V>[]
  variant?: 'list' | 'cards'
  orientation?: 'vertical' | 'horizontal'
}

/** Radio group bound to a string form field. */
export function FormRadioGroupField<T extends FieldValues, V extends string = string>({
  name,
  control,
  label,
  description,
  required,
  disabled,
  className,
  options,
  variant,
  orientation,
}: FormRadioGroupFieldProps<T, V>) {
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
      <RadioGroup<V>
        name={field.name}
        value={field.value}
        onValueChange={field.onChange}
        options={options}
        variant={variant}
        orientation={orientation}
      />
    </Field>
  )
}
