import { Check, Minus } from 'lucide-react'
import { Checkbox as CheckboxPrimitive } from 'radix-ui'
import { useId, type ComponentPropsWithRef, type ReactNode } from 'react'

import { cn } from '@/lib/cn'

import { useFieldControl } from './fieldContext'

export interface CheckboxProps extends Omit<
  ComponentPropsWithRef<typeof CheckboxPrimitive.Root>,
  'children'
> {
  /** Inline label rendered next to the box. */
  label?: ReactNode
  description?: ReactNode
}

/** Checkbox with optional inline label/description; supports 'indeterminate'. */
export function Checkbox({ label, description, className, id, ...props }: CheckboxProps) {
  const generated = useId()
  const field = useFieldControl({ ...props, id })
  const controlId = field.id ?? `checkbox-${generated}`
  const box = (
    <CheckboxPrimitive.Root
      {...props}
      id={controlId}
      aria-describedby={field['aria-describedby']}
      aria-invalid={field['aria-invalid']}
      disabled={field.disabled}
      className={cn(
        'peer grid size-4 shrink-0 place-items-center rounded-xs border border-line-strong bg-surface-inset shadow-xs',
        'transition-colors duration-150 hover:border-fg-subtle',
        'data-[state=checked]:border-accent data-[state=checked]:bg-accent data-[state=checked]:text-accent-fg',
        'data-[state=indeterminate]:border-accent data-[state=indeterminate]:bg-accent data-[state=indeterminate]:text-accent-fg',
        'disabled:cursor-not-allowed disabled:opacity-50 aria-invalid:border-down/70',
        label ? null : className,
      )}
    >
      <CheckboxPrimitive.Indicator className="data-[state=checked]:animate-pop-in">
        {props.checked === 'indeterminate' ? (
          <Minus className="size-3" strokeWidth={3} aria-hidden />
        ) : (
          <Check className="size-3" strokeWidth={3} aria-hidden />
        )}
      </CheckboxPrimitive.Indicator>
    </CheckboxPrimitive.Root>
  )
  if (!label) return box
  return (
    <div className={cn('flex items-start gap-2.5', className)}>
      <span className="mt-0.5 flex">{box}</span>
      <span className="flex flex-col gap-0.5">
        <label htmlFor={controlId} className="text-sm text-fg select-none peer-disabled:opacity-50">
          {label}
        </label>
        {description ? <span className="text-xs text-fg-subtle">{description}</span> : null}
      </span>
    </div>
  )
}
