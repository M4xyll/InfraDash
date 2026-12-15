import { Eye, EyeOff, KeyRound, TriangleAlert } from 'lucide-react'
import { useState, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { cn } from '@/lib/cn'

import { CopyButton } from './CopyButton'
import { IconButton } from './IconButton'

export interface SecretRevealProps {
  /** The secret, shown once (API token, enrollment token...). */
  secret: string
  /** Label above the value (default "Secret"). */
  label?: ReactNode
  /** Warning text; defaults to the generic "shown only once" message. */
  warning?: ReactNode
  /** Start masked (default false: users came here to copy it). */
  masked?: boolean
  className?: string
}

/**
 * Displays a secret that the server will never return again, with copy and a
 * clear warning. Pair it with a "Done" button that discards the value.
 */
export function SecretReveal({
  secret,
  label,
  warning,
  masked = false,
  className,
}: SecretRevealProps) {
  const { t } = useTranslation()
  const [hidden, setHidden] = useState(masked)
  return (
    <div className={cn('flex flex-col gap-2', className)}>
      <div className="flex items-center gap-1.5 text-sm font-medium text-fg">
        <KeyRound className="size-4 text-fg-subtle" aria-hidden />
        {label ?? t('common:secret.label')}
      </div>
      <div className="flex items-center gap-1 rounded-lg border border-accent-line bg-accent-soft p-1 pl-3">
        <code
          className={cn(
            'min-w-0 flex-1 font-mono text-[0.8rem] break-all text-fg select-all',
            hidden && 'tracking-widest',
          )}
          aria-label={hidden ? t('common:secret.hidden') : undefined}
        >
          {hidden ? '•'.repeat(Math.min(secret.length, 32)) : secret}
        </code>
        <IconButton
          size="sm"
          label={hidden ? t('common:secret.show') : t('common:secret.hide')}
          icon={hidden ? <Eye /> : <EyeOff />}
          onClick={() => setHidden((h) => !h)}
        />
        <CopyButton value={secret} variant="primary" size="sm">
          {t('common:actions.copy')}
        </CopyButton>
      </div>
      <p className="flex items-start gap-1.5 text-xs text-degraded">
        <TriangleAlert className="mt-px size-3.5 shrink-0" aria-hidden />
        <span>{warning ?? t('common:secret.warning')}</span>
      </p>
    </div>
  )
}
