import { ArrowRight } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { StatusBadge } from '@/components/data/StatusBadge'
import { cn } from '@/lib/cn'
import type { StatusKind } from '@/lib/status'

/** "Up → Down" as two status badges. An empty `from` (first status) reads "New". */
export function StatusTransition({
  from,
  to,
  kind,
  className,
}: {
  from: string
  to: string
  kind: Extract<StatusKind, 'asset' | 'monitor'>
  className?: string
}) {
  const { t } = useTranslation('monitoring')
  return (
    <span className={cn('inline-flex shrink-0 items-center gap-1', className)}>
      {from ? (
        <StatusBadge kind={kind} status={from} variant="plain" className="text-xs" />
      ) : (
        <span className="text-xs text-fg-subtle">{t('events.new')}</span>
      )}
      <ArrowRight className="size-3 text-fg-faint" aria-hidden />
      <span className="sr-only">{t('events.becomes')}</span>
      <StatusBadge kind={kind} status={to} />
    </span>
  )
}
