import { useController, useFormContext, type FieldError } from 'react-hook-form'

import { fieldErrorMessage } from '@/components/forms/fieldError'
import { FormNumberField } from '@/components/forms/FormNumberField'
import { FormSelectField } from '@/components/forms/FormSelectField'
import { FormSwitchField } from '@/components/forms/FormSwitchField'
import { FormTextareaField } from '@/components/forms/FormTextareaField'
import { FormTextField } from '@/components/forms/FormTextField'
import { Field } from '@/components/ui/Field'

import { fieldControl } from '../../schema/fieldSchema'
import type { SchemaContext, SchemaField, SchemaFormValues } from '../../schema/types'

import { SecretField } from './SecretField'
import { StringListInput } from './StringListInput'

export interface SchemaFieldControlProps {
  field: SchemaField
  ctx: SchemaContext
  disabled?: boolean
  /** Stored secret to enter again: label of the changed field that requires it. */
  reenterBecause?: string | null
}

/** Renders one generated field with the control its type calls for. */
export function SchemaFieldControl({
  field,
  ctx,
  disabled,
  reenterBecause,
}: SchemaFieldControlProps) {
  const { control } = useFormContext<SchemaFormValues>()
  const name = `config.${field.key}` as const
  const common = {
    control,
    name,
    label: field.label,
    description: field.help,
    required: field.required,
    disabled,
  }
  switch (fieldControl(field)) {
    case 'secret':
      return (
        <SecretField field={field} ctx={ctx} disabled={disabled} reenterBecause={reenterBecause} />
      )
    case 'secret_textarea':
      return (
        <SecretField
          field={field}
          ctx={ctx}
          disabled={disabled}
          reenterBecause={reenterBecause}
          multiline
        />
      )
    case 'boolean':
      return (
        <div className="rounded-md border border-line-subtle bg-surface-2/40 px-3 py-2.5">
          <FormSwitchField {...common} />
        </div>
      )
    case 'number':
      return <FormNumberField {...common} decimal placeholder={field.placeholder} />
    case 'select':
      return (
        <FormSelectField
          {...common}
          placeholder={field.placeholder}
          options={(field.options ?? []).map((o) => ({ value: o.value, label: o.label }))}
        />
      )
    case 'textarea':
      return (
        <FormTextareaField
          {...common}
          placeholder={field.placeholder}
          rows={4}
          mono
          spellCheck={false}
        />
      )
    case 'string_list':
      return <StringListField field={field} disabled={disabled} />
    case 'url':
      return (
        <FormTextField
          {...common}
          type="url"
          inputMode="url"
          mono
          placeholder={field.placeholder}
          autoComplete="off"
          spellCheck={false}
        />
      )
    default:
      return (
        <FormTextField
          {...common}
          placeholder={field.placeholder}
          autoComplete="off"
          spellCheck={false}
        />
      )
  }
}

function StringListField({ field, disabled }: { field: SchemaField; disabled?: boolean }) {
  const { control } = useFormContext<SchemaFormValues>()
  const {
    field: { ref, ...bind },
    fieldState,
  } = useController({ control, name: `config.${field.key}` })
  // The list's own error, else the first entry error ("config.ip_blocks.2").
  const error = fieldState.error?.message
    ? fieldState.error
    : (firstItemError(fieldState.error) ?? fieldState.error)
  return (
    <Field
      label={field.label}
      description={field.help}
      required={field.required}
      disabled={disabled}
      error={fieldErrorMessage(error)}
    >
      <StringListInput
        ref={ref}
        name={bind.name}
        value={Array.isArray(bind.value) ? bind.value : EMPTY}
        onChange={bind.onChange}
        onBlur={bind.onBlur}
        placeholder={field.placeholder}
        disabled={disabled}
      />
    </Field>
  )
}

const EMPTY: readonly string[] = []

function firstItemError(error: unknown): FieldError | undefined {
  if (!error || typeof error !== 'object') return undefined
  for (const value of Object.values(error as Record<string, unknown>)) {
    if (value && typeof value === 'object' && 'message' in value) return value as FieldError
  }
  return undefined
}
