import { RadioGroup as RadioGroupPrimitive } from 'radix-ui'
import type { ReactNode } from 'react'

import { cn } from '@/lib/cn'

import { useFieldContext, useFieldControl } from './fieldContext'

export interface RadioOption<V extends string = string> {
  value: V
  label: ReactNode
  description?: ReactNode
  icon?: ReactNode
  disabled?: boolean
}

export interface RadioGroupProps<V extends string = string> {
  value: V | undefined
  onValueChange: (value: V) => void
  options: readonly RadioOption<V>[]
  /** 'list' = classic radios; 'cards' = selectable tiles (for few, important choices). */
  variant?: 'list' | 'cards'
  orientation?: 'vertical' | 'horizontal'
  disabled?: boolean
  name?: string
  className?: string
  'aria-label'?: string
  'aria-describedby'?: string
}

/** Single choice among a few visible options. */
export function RadioGroup<V extends string = string>({
  value,
  onValueChange,
  options,
  variant = 'list',
  orientation = 'vertical',
  name,
  className,
  'aria-label': ariaLabel,
  ...props
}: RadioGroupProps<V>) {
  const field = useFieldControl(props)
  const labelId = useFieldContext()?.labelId
  return (
    <RadioGroupPrimitive.Root
      value={value}
      onValueChange={(v) => onValueChange(v as V)}
      disabled={field.disabled}
      name={name}
      orientation={orientation}
      aria-label={ariaLabel}
      aria-labelledby={ariaLabel ? undefined : labelId}
      aria-describedby={field['aria-describedby']}
      className={cn(
        variant === 'cards'
          ? cn(
              'grid gap-2',
              orientation === 'horizontal' ? 'auto-cols-fr grid-flow-col' : 'grid-cols-1',
            )
          : cn(
              'flex gap-2.5',
              orientation === 'horizontal' ? 'flex-row flex-wrap gap-x-5' : 'flex-col',
            ),
        className,
      )}
    >
      {options.map((option) => {
        const id = `${field.id ?? name ?? 'radio'}-${option.value}`
        if (variant === 'cards') {
          return (
            <RadioGroupPrimitive.Item
              key={option.value}
              id={id}
              value={option.value}
              disabled={option.disabled}
              className={cn(
                'group flex items-start gap-3 rounded-lg border border-line bg-surface-inset p-3 text-left',
                'transition-[border-color,background-color,box-shadow] duration-150 hover:border-line-strong',
                'data-[state=checked]:border-accent data-[state=checked]:bg-accent-soft data-[state=checked]:shadow-[0_0_0_1px_var(--c-accent)]',
                'disabled:cursor-not-allowed disabled:opacity-50',
              )}
            >
              {option.icon ? (
                <span className="mt-0.5 flex shrink-0 text-fg-subtle group-data-[state=checked]:text-accent-ink [&_svg]:size-4">
                  {option.icon}
                </span>
              ) : null}
              <span className="flex flex-1 flex-col gap-0.5">
                <span className="text-sm font-medium text-fg">{option.label}</span>
                {option.description ? (
                  <span className="text-xs text-fg-subtle">{option.description}</span>
                ) : null}
              </span>
              <span className="mt-0.5 grid size-4 shrink-0 place-items-center rounded-full border border-line-strong group-data-[state=checked]:border-accent">
                <RadioGroupPrimitive.Indicator className="size-2 rounded-full bg-accent" />
              </span>
            </RadioGroupPrimitive.Item>
          )
        }
        return (
          <div key={option.value} className="flex items-start gap-2.5">
            <RadioGroupPrimitive.Item
              id={id}
              value={option.value}
              disabled={option.disabled}
              className={cn(
                'mt-0.5 grid size-4 shrink-0 place-items-center rounded-full border border-line-strong bg-surface-inset',
                'transition-colors hover:border-fg-subtle data-[state=checked]:border-accent',
                'disabled:cursor-not-allowed disabled:opacity-50',
              )}
            >
              <RadioGroupPrimitive.Indicator className="size-2 rounded-full bg-accent data-[state=checked]:animate-pop-in" />
            </RadioGroupPrimitive.Item>
            <span className="flex flex-col gap-0.5">
              <label htmlFor={id} className="text-sm text-fg select-none">
                {option.label}
              </label>
              {option.description ? (
                <span className="text-xs text-fg-subtle">{option.description}</span>
              ) : null}
            </span>
          </div>
        )
      })}
    </RadioGroupPrimitive.Root>
  )
}
