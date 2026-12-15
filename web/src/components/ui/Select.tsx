import { Check, ChevronDown } from 'lucide-react'
import { Select as SelectPrimitive } from 'radix-ui'
import type { ReactNode } from 'react'

import { cn } from '@/lib/cn'

import { useFieldControl } from './fieldContext'
import { controlBase, controlSizes, type ControlSize } from './inputStyles'

export interface SelectOption<V extends string = string> {
  value: V
  label: ReactNode
  /** Plain-text label used for typeahead when `label` is not a string. */
  textValue?: string
  description?: ReactNode
  icon?: ReactNode
  disabled?: boolean
}

export interface SelectProps<V extends string = string> {
  value: V | undefined
  onValueChange: (value: V) => void
  options: readonly SelectOption<V>[]
  placeholder?: ReactNode
  size?: ControlSize
  disabled?: boolean
  required?: boolean
  id?: string
  name?: string
  className?: string
  /** Accessible name when there is no visible <Field> label. */
  'aria-label'?: string
  'aria-describedby'?: string
  'aria-invalid'?: boolean
  onBlur?: () => void
}

/**
 * Accessible single-select (Radix). Values must be non-empty strings: model
 * "none" with a sentinel such as 'none' and map it in your form schema.
 */
export function Select<V extends string = string>({
  value,
  onValueChange,
  options,
  placeholder,
  size = 'md',
  className,
  name,
  onBlur,
  'aria-label': ariaLabel,
  ...props
}: SelectProps<V>) {
  const field = useFieldControl(props)
  return (
    <SelectPrimitive.Root
      value={value}
      onValueChange={(v) => onValueChange(v as V)}
      disabled={field.disabled}
      required={field.required}
      name={name}
      onOpenChange={(open) => {
        if (!open) onBlur?.()
      }}
    >
      <SelectPrimitive.Trigger
        id={field.id}
        aria-label={ariaLabel}
        aria-describedby={field['aria-describedby']}
        aria-invalid={field['aria-invalid']}
        className={cn(
          controlBase,
          controlSizes[size],
          'flex items-center justify-between gap-2 text-left data-placeholder:text-fg-faint [&>span]:truncate',
          className,
        )}
      >
        <SelectPrimitive.Value placeholder={placeholder} />
        <SelectPrimitive.Icon className="shrink-0 text-fg-subtle">
          <ChevronDown className="size-4" aria-hidden />
        </SelectPrimitive.Icon>
      </SelectPrimitive.Trigger>
      <SelectPrimitive.Portal>
        <SelectPrimitive.Content
          position="popper"
          sideOffset={4}
          collisionPadding={8}
          className={cn(
            'z-popover max-h-(--radix-select-content-available-height) min-w-(--radix-select-trigger-width) overflow-hidden',
            'rounded-lg border border-line bg-surface-3 shadow-md',
            'origin-(--radix-select-content-transform-origin) data-[state=closed]:animate-pop-out data-[state=open]:animate-pop-in',
          )}
        >
          <SelectPrimitive.Viewport className="p-1">
            {options.map((option) => (
              <SelectPrimitive.Item
                key={option.value}
                value={option.value}
                disabled={option.disabled}
                textValue={
                  option.textValue ??
                  (typeof option.label === 'string' ? option.label : option.value)
                }
                className={cn(
                  'relative flex cursor-default items-start gap-2 rounded-sm py-1.5 pr-8 pl-2 text-sm text-fg outline-none select-none',
                  'data-disabled:opacity-50 data-highlighted:bg-accent-soft data-highlighted:text-fg',
                )}
              >
                {option.icon ? (
                  <span className="mt-0.5 flex text-fg-subtle [&_svg]:size-4">{option.icon}</span>
                ) : null}
                <span className="flex min-w-0 flex-col">
                  <SelectPrimitive.ItemText>{option.label}</SelectPrimitive.ItemText>
                  {option.description ? (
                    <span className="text-xs text-fg-subtle">{option.description}</span>
                  ) : null}
                </span>
                <SelectPrimitive.ItemIndicator className="absolute top-2 right-2 text-accent-ink">
                  <Check className="size-3.5" aria-hidden />
                </SelectPrimitive.ItemIndicator>
              </SelectPrimitive.Item>
            ))}
          </SelectPrimitive.Viewport>
        </SelectPrimitive.Content>
      </SelectPrimitive.Portal>
    </SelectPrimitive.Root>
  )
}
