import { useController, type FieldValues } from 'react-hook-form'

import { Field } from '@/components/ui/Field'
import { Textarea, type TextareaProps } from '@/components/ui/Textarea'

import { fieldErrorMessage } from './fieldError'
import type { BaseFormFieldProps } from './types'

export type FormTextareaFieldProps<T extends FieldValues> = BaseFormFieldProps<T> &
  Omit<TextareaProps, 'name' | 'value' | 'onChange' | 'onBlur' | 'defaultValue'>

/** Multi-line text bound to a form field. */
export function FormTextareaField<T extends FieldValues>({
  name,
  control,
  label,
  description,
  required,
  disabled,
  className,
  ...props
}: FormTextareaFieldProps<T>) {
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
      <Textarea
        {...props}
        ref={ref}
        name={bind.name}
        value={bind.value ?? ''}
        onChange={bind.onChange}
        onBlur={bind.onBlur}
      />
    </Field>
  )
}
