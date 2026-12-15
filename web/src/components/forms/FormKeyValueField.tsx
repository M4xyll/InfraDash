import { useController, type FieldValues } from 'react-hook-form'

import { Field } from '@/components/ui/Field'

import { fieldErrorMessage } from './fieldError'
import { KeyValueEditor, type KeyValueEditorProps } from './KeyValueEditor'
import type { BaseFormFieldProps } from './types'

export type FormKeyValueFieldProps<T extends FieldValues> = BaseFormFieldProps<T> &
  Pick<KeyValueEditorProps, 'maxEntries' | 'keyPlaceholder' | 'valuePlaceholder'>

/** Key/value editor bound to a `Record<string, string>` form field. */
export function FormKeyValueField<T extends FieldValues>({
  name,
  control,
  label,
  description,
  required,
  disabled,
  className,
  ...props
}: FormKeyValueFieldProps<T>) {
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
      <KeyValueEditor
        {...props}
        value={field.value ?? {}}
        onChange={field.onChange}
        onBlur={field.onBlur}
        disabled={disabled}
      />
    </Field>
  )
}
