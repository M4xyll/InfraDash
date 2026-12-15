import { useController, type FieldValues } from 'react-hook-form'

import { Field } from '@/components/ui/Field'
import { useFieldControl } from '@/components/ui/fieldContext'

import { fieldErrorMessage } from './fieldError'
import { TagsInput, type TagsInputProps } from './TagsInput'
import type { BaseFormFieldProps } from './types'

export type FormTagsFieldProps<T extends FieldValues> = BaseFormFieldProps<T> &
  Pick<TagsInputProps, 'suggestions' | 'placeholder' | 'maxTags'>

/** Tags editor bound to a `string[]` form field. */
export function FormTagsField<T extends FieldValues>({
  name,
  control,
  label,
  description,
  required,
  disabled,
  className,
  ...props
}: FormTagsFieldProps<T>) {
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
      <BoundTags
        value={(field.value as string[] | undefined) ?? []}
        onChange={field.onChange}
        onBlur={field.onBlur}
        disabled={disabled}
        {...props}
      />
    </Field>
  )
}

function BoundTags(props: TagsInputProps) {
  const control = useFieldControl({})
  return (
    <TagsInput
      {...props}
      id={control.id}
      aria-describedby={control['aria-describedby']}
      aria-invalid={control['aria-invalid'] === true ? true : undefined}
    />
  )
}
