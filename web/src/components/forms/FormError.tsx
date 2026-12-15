import { CircleAlert } from 'lucide-react'
import { useFormState } from 'react-hook-form'

import { cn } from '@/lib/cn'

/** Non-field error of the enclosing <Form> (server error, unmatched 422 keys). */
export function FormError({ className }: { className?: string }) {
  const { errors } = useFormState()
  const root = errors.root as { server?: { message?: string }; message?: string } | undefined
  const message = root?.server?.message ?? root?.message
  if (!message) return null
  return (
    <div
      role="alert"
      className={cn(
        'flex items-start gap-2 rounded-md border border-down/30 bg-down-soft px-3 py-2 text-sm whitespace-pre-line text-fg',
        className,
      )}
    >
      <CircleAlert className="mt-0.5 size-4 shrink-0 text-down" aria-hidden />
      <span>{message}</span>
    </div>
  )
}
