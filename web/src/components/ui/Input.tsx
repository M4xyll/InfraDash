import type { ComponentPropsWithRef, ReactNode } from 'react'

import { cn } from '@/lib/cn'

import { useFieldControl } from './fieldContext'
import { controlBase, controlSizes, type ControlSize } from './inputStyles'

export interface InputProps extends Omit<ComponentPropsWithRef<'input'>, 'size' | 'prefix'> {
  size?: ControlSize
  /** Element inside the field, before the text (icon, unit...). */
  prefix?: ReactNode
  /** Element inside the field, after the text (unit, action...). */
  suffix?: ReactNode
  /** Monospace (IPs, CIDRs, tokens). */
  mono?: boolean
}

/** Text input. Inside a <Field>, id and aria attributes are wired automatically. */
export function Input({ size = 'md', prefix, suffix, mono, className, ...props }: InputProps) {
  const field = useFieldControl(props)
  const input = (
    <input
      {...props}
      {...field}
      className={cn(
        controlBase,
        controlSizes[size],
        mono && 'font-mono text-[0.8125rem]',
        prefix ? 'pl-8' : null,
        suffix ? 'pr-10' : null,
        className,
      )}
    />
  )
  if (!prefix && !suffix) return input
  return (
    <div className="relative flex w-full items-center">
      {prefix ? (
        <span className="pointer-events-none absolute left-2.5 flex items-center text-fg-subtle [&_svg]:size-4">
          {prefix}
        </span>
      ) : null}
      {input}
      {suffix ? (
        <span className="absolute right-2 flex items-center text-xs text-fg-subtle [&_svg]:size-4">
          {suffix}
        </span>
      ) : null}
    </div>
  )
}
