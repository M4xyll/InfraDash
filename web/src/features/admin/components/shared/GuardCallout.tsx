import { CircleAlert } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { cn } from '@/lib/cn'

import { describeGuardError } from '../../lib/guardErrors'

/** Inline explanation of a failed action (server guards first, in the user's language). */
export function GuardCallout({ error, className }: { error: unknown; className?: string }) {
  const { t } = useTranslation()
  if (!error) return null
  const { title, description } = describeGuardError(error, t)
  return (
    <div
      role="alert"
      className={cn(
        'flex items-start gap-2 rounded-md border border-down/30 bg-down-soft px-3 py-2 text-sm text-fg',
        className,
      )}
    >
      <CircleAlert className="mt-0.5 size-4 shrink-0 text-down" aria-hidden />
      <span className="flex flex-col gap-0.5">
        <span className="font-medium">{title}</span>
        {description ? <span className="text-fg-muted">{description}</span> : null}
      </span>
    </div>
  )
}
