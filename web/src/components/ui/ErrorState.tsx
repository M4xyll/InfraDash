import { CloudOff, RefreshCw, ShieldAlert, TriangleAlert } from 'lucide-react'
import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { hasStatus, isConnectionError } from '@/api/errors'
import { cn } from '@/lib/cn'
import { describeError } from '@/lib/errorMessage'

import { Button } from './Button'

export interface ErrorStateProps {
  error: unknown
  /** Shows a retry button (pass the query's `refetch`). */
  onRetry?: () => void
  retrying?: boolean
  title?: ReactNode
  size?: 'compact' | 'default'
  className?: string
}

/**
 * Failed-to-load state. Explains what went wrong (connection, permission,
 * server) and how to recover.
 */
export function ErrorState({
  error,
  onRetry,
  retrying,
  title,
  size = 'default',
  className,
}: ErrorStateProps) {
  const { t } = useTranslation()
  const offline = isConnectionError(error)
  const forbidden = hasStatus(error, 403)
  const described = describeError(error, t)
  const Icon = offline ? CloudOff : forbidden ? ShieldAlert : TriangleAlert
  const heading = title ?? (offline ? t('common:errors.connection.title') : described.title)
  const body = offline ? t('common:errors.connection.description') : described.description

  return (
    <div
      role="alert"
      className={cn(
        'flex flex-col items-center justify-center text-center',
        size === 'compact' ? 'gap-2 px-4 py-8' : 'gap-3 px-6 py-14',
        className,
      )}
    >
      <div
        className={cn(
          'grid size-11 place-items-center rounded-lg border [&_svg]:size-5',
          offline
            ? 'border-line bg-surface-2 text-fg-subtle'
            : 'border-down/25 bg-down-soft text-down',
        )}
      >
        <Icon aria-hidden />
      </div>
      <div className="flex max-w-md flex-col gap-1">
        <h3 className="text-md font-semibold text-fg">{heading}</h3>
        {body ? <p className="text-sm text-fg-subtle">{body}</p> : null}
      </div>
      {onRetry ? (
        <Button size="sm" icon={<RefreshCw />} onClick={onRetry} loading={retrying}>
          {t('common:actions.retry')}
        </Button>
      ) : null}
    </div>
  )
}
