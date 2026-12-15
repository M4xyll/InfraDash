import { useController, useFormContext } from 'react-hook-form'
import type { ReactNode } from 'react'

import { fieldErrorMessage } from '@/components/forms/fieldError'
import { Field } from '@/components/ui/Field'
import { Select, type SelectOption } from '@/components/ui/Select'

import type { AssetFormInput } from '../../lib/assetSchema'

/** Radix Select items cannot hold '': the empty choice travels as this sentinel. */
const NONE = '__none__'

type StringField = 'subtype' | 'hypervisor' | 'currency'

export interface OptionalSelectFieldProps {
  name: StringField
  label: ReactNode
  description?: ReactNode
  options: readonly SelectOption[]
  noneLabel: string
  disabled?: boolean
  className?: string
}

/**
 * Select over a string field where '' means "not set". A current value
 * missing from `options` (e.g. reported by discovery) stays selectable.
 */
export function OptionalSelectField({
  name,
  label,
  description,
  options,
  noneLabel,
  disabled,
  className,
}: OptionalSelectFieldProps) {
  const { control } = useFormContext<AssetFormInput>()
  const { field, fieldState } = useController({ control, name })
  const value = field.value
  const known = options.some((o) => o.value === value)
  const all: SelectOption[] = [
    { value: NONE, label: noneLabel },
    ...(value && !known ? [{ value, label: value }] : []),
    ...options,
  ]
  return (
    <Field
      label={label}
      description={description}
      error={fieldErrorMessage(fieldState.error)}
      disabled={disabled}
      className={className}
    >
      <Select
        name={field.name}
        value={value || NONE}
        onValueChange={(v) => field.onChange(v === NONE ? '' : v)}
        onBlur={field.onBlur}
        options={all}
        disabled={disabled}
      />
    </Field>
  )
}
