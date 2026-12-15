import { CloudOff, RefreshCw } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/Button'
import { cn } from '@/lib/cn'

export interface ConnectionNoticeProps {
  onRetry?: () => void
  retrying?: boolean
  className?: string
}

/** Inline "server unreachable" notice for the public pages. */
export function ConnectionNotice({ onRetry, retrying, className }: ConnectionNoticeProps) {
  const { t } = useTranslation()
  return (
    <div
      role="alert"
      className={cn(
        'flex items-start gap-3 rounded-lg border border-line bg-surface-2/70 px-3.5 py-3',
        className,
      )}
    >
      <CloudOff className="mt-0.5 size-4 shrink-0 text-fg-subtle" aria-hidden />
      <div className="flex min-w-0 flex-1 flex-col items-start gap-0.5">
        <p className="text-sm font-medium text-fg">{t('common:errors.connection.title')}</p>
        <p className="text-sm text-fg-subtle">{t('auth:connection.description')}</p>
        {onRetry ? (
          <Button
            size="sm"
            variant="outline"
            icon={<RefreshCw />}
            onClick={onRetry}
            loading={retrying}
            className="mt-2"
          >
            {t('common:actions.retry')}
          </Button>
        ) : null}
      </div>
    </div>
  )
}
