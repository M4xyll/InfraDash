import { createContext, useContext, type AriaAttributes } from 'react'

/** Ids and state shared by a Field with its control (Input, Select, ...). */
export interface FieldContextValue {
  id: string
  /** Id of the visible label (for aria-labelledby on composite widgets). */
  labelId?: string
  descriptionId?: string
  errorId?: string
  invalid: boolean
  required: boolean
  disabled: boolean
}

export const FieldContext = createContext<FieldContextValue | null>(null)

/** The enclosing Field, if any. */
export function useFieldContext(): FieldContextValue | null {
  return useContext(FieldContext)
}

/**
 * Props a control spreads to be wired to its Field: id, aria-describedby,
 * aria-invalid, aria-required. Explicit props passed to the control win.
 */
export function useFieldControl(props: {
  id?: string
  'aria-describedby'?: string
  'aria-invalid'?: AriaAttributes['aria-invalid']
  required?: boolean
  disabled?: boolean
}) {
  const field = useContext(FieldContext)
  const describedBy = [
    props['aria-describedby'],
    field?.descriptionId,
    field?.invalid ? field.errorId : undefined,
  ]
    .filter(Boolean)
    .join(' ')
  return {
    id: props.id ?? field?.id,
    'aria-describedby': describedBy || undefined,
    'aria-invalid': props['aria-invalid'] ?? (field?.invalid ? true : undefined),
    required: props.required ?? field?.required,
    disabled: props.disabled ?? field?.disabled,
  }
}
