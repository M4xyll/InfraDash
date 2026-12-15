import { Label as LabelPrimitive } from 'radix-ui'
import type { ComponentPropsWithRef } from 'react'

import { cn } from '@/lib/cn'

export interface LabelProps extends ComponentPropsWithRef<typeof LabelPrimitive.Root> {
  /** Appends a discreet required marker (the input itself carries aria-required). */
  required?: boolean
}

/** Form label. */
export function Label({ className, required, children, ...props }: LabelProps) {
  return (
    <LabelPrimitive.Root
      className={cn(
        'inline-flex items-center gap-1 text-sm font-medium text-fg select-none',
        className,
      )}
      {...props}
    >
      {children}
      {required ? (
        <span aria-hidden className="text-fg-subtle">
          *
        </span>
      ) : null}
    </LabelPrimitive.Root>
  )
}
