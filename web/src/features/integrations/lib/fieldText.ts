import type { IntegrationType } from '@/api/types'

import type { SchemaField } from '../schema/types'

/** Returns the translation of a key, or undefined when the locale has none. */
export type Lookup = (key: string) => string | undefined

/**
 * Server labels are English. Built-in types get translations from the
 * `integrations` namespace (types.<type>.…); anything the namespace does not
 * know keeps the server text, so new backend types need no frontend change.
 */
export function localizeType(
  type: IntegrationType,
  lookup: Lookup,
): IntegrationType & { fields: SchemaField[] } {
  const base = `integrations:types.${type.type}`
  return {
    ...type,
    name: lookup(`${base}.name`) ?? type.name,
    description: lookup(`${base}.description`) ?? type.description,
    fields: type.fields.map((field) => {
      const key = `${base}.fields.${field.key}`
      const localized: SchemaField = {
        ...field,
        label: lookup(`${key}.label`) ?? field.label,
      }
      const help = lookup(`${key}.help`) ?? field.help
      const placeholder = lookup(`${key}.placeholder`) ?? field.placeholder
      if (help) localized.help = help
      if (placeholder) localized.placeholder = placeholder
      return localized
    }),
  }
}
