import { useId, useMemo, type ReactNode } from 'react'

import { cn } from '@/lib/cn'

import { FieldContext, type FieldContextValue } from './fieldContext'
import { Label } from './Label'

export interface FieldProps {
  label?: ReactNode
  /** Helper text under the control. */
  description?: ReactNode
  /** Error message (replaces nothing: shown under the description). */
  error?: ReactNode
  required?: boolean
  disabled?: boolean
  /** Control id (generated when omitted). */
  id?: string
  /** Element rendered at the right of the label row (e.g. a link). */
  labelAside?: ReactNode
  className?: string
  children: ReactNode
}

/**
 * Label + control + description + error, wired for accessibility: the
 * control (Input, Textarea, Select, Combobox...) picks up id/aria-* from
 * context automatically.
 */
export function Field({
  label,
  description,
  error,
  required = false,
  disabled = false,
  id,
  labelAside,
  className,
  children,
}: FieldProps) {
  const generated = useId()
  const controlId = id ?? `field-${generated}`
  const invalid = Boolean(error)
  const value = useMemo<FieldContextValue>(
    () => ({
      id: controlId,
      labelId: label ? `${controlId}-label` : undefined,
      descriptionId: description ? `${controlId}-description` : undefined,
      errorId: `${controlId}-error`,
      invalid,
      required,
      disabled,
    }),
    [controlId, label, description, invalid, required, disabled],
  )

  return (
    <FieldContext.Provider value={value}>
      <div className={cn('flex flex-col gap-1.5', disabled && 'opacity-60', className)}>
        {label || labelAside ? (
          <div className="flex items-baseline justify-between gap-2">
            {label ? (
              <Label id={value.labelId} htmlFor={controlId} required={required}>
                {label}
              </Label>
            ) : (
              <span />
            )}
            {labelAside}
          </div>
        ) : null}
        {children}
        {description ? (
          <p id={value.descriptionId} className="text-xs text-fg-subtle">
            {description}
          </p>
        ) : null}
        {invalid ? (
          <p
            id={value.errorId}
            role="alert"
            className="flex items-start gap-1 text-xs font-medium text-down"
          >
            {error}
          </p>
        ) : null}
      </div>
    </FieldContext.Provider>
  )
}
