import type { ReactNode } from 'react'
import { useController, type FieldValues } from 'react-hook-form'

import { Field } from '@/components/ui/Field'
import type { InputProps } from '@/components/ui/Input'

import { fieldErrorMessage } from './fieldError'
import { PasswordInput } from './PasswordInput'
import type { BaseFormFieldProps } from './types'

export type FormPasswordFieldProps<T extends FieldValues> = BaseFormFieldProps<T> &
  Omit<
    InputProps,
    'name' | 'value' | 'onChange' | 'onBlur' | 'type' | 'suffix' | 'defaultValue'
  > & {
    /** Rendered under the input (e.g. <PasswordStrength />). */
    below?: ReactNode
    labelAside?: ReactNode
  }

/** Password input (with reveal toggle) bound to a form field. */
export function FormPasswordField<T extends FieldValues>({
  name,
  control,
  label,
  description,
  required,
  disabled,
  className,
  below,
  labelAside,
  ...inputProps
}: FormPasswordFieldProps<T>) {
  const { field, fieldState } = useController({ name, control })
  const { ref, ...bind } = field
  return (
    <Field
      label={label}
      labelAside={labelAside}
      description={description}
      error={fieldErrorMessage(fieldState.error)}
      required={required}
      disabled={disabled}
      className={className}
    >
      <PasswordInput
        {...inputProps}
        ref={ref}
        name={bind.name}
        value={bind.value ?? ''}
        onChange={bind.onChange}
        onBlur={bind.onBlur}
      />
      {below}
    </Field>
  )
}
