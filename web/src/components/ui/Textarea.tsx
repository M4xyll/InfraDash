import type { ComponentPropsWithRef } from 'react'

import { cn } from '@/lib/cn'

import { useFieldControl } from './fieldContext'
import { controlBase } from './inputStyles'

export interface TextareaProps extends ComponentPropsWithRef<'textarea'> {
  mono?: boolean
}

/** Multi-line text input; grows with content up to `max-h-80`. */
export function Textarea({ className, mono, rows = 3, ...props }: TextareaProps) {
  const field = useFieldControl(props)
  return (
    <textarea
      rows={rows}
      {...props}
      {...field}
      className={cn(
        controlBase,
        'field-sizing-content max-h-80 min-h-16 px-2.5 py-1.5 text-sm leading-relaxed',
        mono && 'font-mono text-[0.8125rem]',
        className,
      )}
    />
  )
}
