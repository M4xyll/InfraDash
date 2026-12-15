import { Switch as SwitchPrimitive } from 'radix-ui'
import { useId, type ComponentPropsWithRef, type ReactNode } from 'react'

import { cn } from '@/lib/cn'

import { useFieldControl } from './fieldContext'

export interface SwitchProps extends Omit<
  ComponentPropsWithRef<typeof SwitchPrimitive.Root>,
  'children'
> {
  label?: ReactNode
  description?: ReactNode
  size?: 'sm' | 'md'
}

/** On/off toggle for settings that apply immediately or booleans in forms. */
export function Switch({ label, description, size = 'md', className, id, ...props }: SwitchProps) {
  const generated = useId()
  const field = useFieldControl({ ...props, id })
  const controlId = field.id ?? `switch-${generated}`
  const control = (
    <SwitchPrimitive.Root
      {...props}
      id={controlId}
      aria-describedby={field['aria-describedby']}
      disabled={field.disabled}
      className={cn(
        'group relative inline-flex shrink-0 items-center rounded-full border border-line-strong bg-surface-3 p-px',
        'transition-colors duration-200 data-[state=checked]:border-accent data-[state=checked]:bg-accent',
        'disabled:cursor-not-allowed disabled:opacity-50',
        size === 'sm' ? 'h-4 w-7' : 'h-5 w-9',
        label ? null : className,
      )}
    >
      <SwitchPrimitive.Thumb
        className={cn(
          'pointer-events-none block rounded-full bg-fg-muted shadow-sm transition-transform duration-200 ease-out',
          'group-data-[state=checked]:bg-accent-fg',
          size === 'sm'
            ? 'size-3 data-[state=checked]:translate-x-3'
            : 'size-4 data-[state=checked]:translate-x-4',
        )}
      />
    </SwitchPrimitive.Root>
  )
  if (!label) return control
  return (
    <div className={cn('flex items-start justify-between gap-4', className)}>
      <span className="flex flex-col gap-0.5">
        <label htmlFor={controlId} className="text-sm text-fg select-none">
          {label}
        </label>
        {description ? <span className="text-xs text-fg-subtle">{description}</span> : null}
      </span>
      <span className="mt-0.5 flex">{control}</span>
    </div>
  )
}
