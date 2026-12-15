import type { ReactNode } from 'react'
import type { Control, FieldPath, FieldValues } from 'react-hook-form'

/** Props shared by every Form*Field component. */
export interface BaseFormFieldProps<T extends FieldValues> {
  /** Field path in the form values (dotted for nested: "config.chat_id"). */
  name: FieldPath<T>
  label?: ReactNode
  description?: ReactNode
  required?: boolean
  disabled?: boolean
  className?: string
  /** Defaults to the enclosing <Form>'s control. */
  control?: Control<T>
}
