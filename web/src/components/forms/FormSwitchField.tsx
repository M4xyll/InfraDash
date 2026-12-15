import { useId } from 'react'
import { useController, type FieldValues } from 'react-hook-form'

import { Switch } from '@/components/ui/Switch'

import { fieldErrorMessage } from './fieldError'
import type { BaseFormFieldProps } from './types'

/**
 * Switch with label/description bound to a boolean form field. Its error
 * (zod, or a 422 detail such as `config.verify_tls`) is shown under it and
 * announced; without it a refused submit would look like nothing happened.
 */
export function FormSwitchField<T extends FieldValues>({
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
  const errorId = `${useId()}-error`
  return (
    <div className={className}>
      <Switch
        ref={ref}
        name={bind.name}
        checked={Boolean(bind.value)}
        onCheckedChange={bind.onChange}
        onBlur={bind.onBlur}
        disabled={disabled}
        label={label}
        description={description}
        aria-invalid={error ? true : undefined}
        aria-describedby={error ? errorId : undefined}
      />
      {error ? (
        <p id={errorId} role="alert" className="mt-1 text-xs font-medium text-down">
          {error}
        </p>
      ) : null}
    </div>
  )
}
