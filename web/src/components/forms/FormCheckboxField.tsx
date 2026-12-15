import { useController, type FieldValues } from 'react-hook-form'

import { Checkbox } from '@/components/ui/Checkbox'

import { fieldErrorMessage } from './fieldError'
import type { BaseFormFieldProps } from './types'

/** Checkbox with inline label bound to a boolean form field. */
export function FormCheckboxField<T extends FieldValues>({
  name,
  control,
  label,
  description,
  disabled,
  className,
}: BaseFormFieldProps<T>) {
  const { field, fieldState } = useController({ name, control })
  const { ref, ...bind } = field
  const error = fieldErrorMessage(fieldState.error)
  return (
    <div className={className}>
      <Checkbox
        ref={ref}
        name={bind.name}
        checked={Boolean(bind.value)}
        onCheckedChange={(checked) => bind.onChange(checked === true)}
        onBlur={bind.onBlur}
        disabled={disabled}
        label={label}
        description={description}
        aria-invalid={error ? true : undefined}
      />
      {error ? (
        <p role="alert" className="mt-1 ml-6.5 text-xs font-medium text-down">
          {error}
        </p>
      ) : null}
    </div>
  )
}
