import { useFormContext, useWatch } from 'react-hook-form'

import { credentialRetarget } from '../../schema/retarget'
import type { SchemaContext, SchemaField, SchemaFormValues } from '../../schema/types'

import { SchemaFieldControl } from './SchemaFieldControl'

export interface SchemaFormFieldsProps {
  /** Field definitions, labels already localised. */
  fields: readonly SchemaField[]
  ctx: SchemaContext
  disabled?: boolean
}

/**
 * Form generated from a field list (integration types, notification
 * channels). Must sit inside a <Form> whose values contain `config` and
 * `secrets` built by `buildDefaultValues`. While a credential target differs
 * from its stored value, stored secrets ask to be entered again.
 */
export function SchemaFormFields({ fields, ctx, disabled }: SchemaFormFieldsProps) {
  const { control } = useFormContext<SchemaFormValues>()
  const config = useWatch({ control, name: 'config' })
  const retarget = credentialRetarget(fields, ctx, config)
  const changedLabel = fields.find((f) => f.key === retarget.changed[0])?.label ?? null
  return (
    <div className="flex flex-col gap-4">
      {fields.map((field) => (
        <SchemaFieldControl
          key={field.key}
          field={field}
          ctx={ctx}
          disabled={disabled}
          reenterBecause={retarget.secrets.includes(field.key) ? changedLabel : null}
        />
      ))}
    </div>
  )
}
