import { useTranslation } from 'react-i18next'

import { Badge } from '@/components/ui/Badge'
import { cn } from '@/lib/cn'
import { statusLabelKey, statusTone, type StatusKind } from '@/lib/status'

import { StatusDot } from './StatusDot'

export interface StatusBadgeProps {
  status: string
  /** Status family (default 'asset'): asset, monitor, backup, integration, agent, ddos, token, ip. */
  kind?: StatusKind
  size?: 'sm' | 'md'
  /** Text only, without the tinted background. */
  variant?: 'soft' | 'plain'
  className?: string
}

/** Status pill: shape + colour + localised label. */
export function StatusBadge({
  status,
  kind = 'asset',
  size = 'sm',
  variant = 'soft',
  className,
}: StatusBadgeProps) {
  const { t } = useTranslation()
  const tone = statusTone(kind, status)
  const label = t(statusLabelKey(kind, status), { defaultValue: status })
  if (variant === 'plain') {
    return (
      <span className={cn('inline-flex items-center gap-1.5 text-sm text-fg-muted', className)}>
        <StatusDot tone={tone} size={size === 'sm' ? 'sm' : 'md'} />
        {label}
      </span>
    )
  }
  return (
    <Badge tone={tone} size={size} className={cn('gap-1.5', className)}>
      <span className="flex items-center gap-1.5">
        <StatusDot tone={tone} size="sm" />
        {label}
      </span>
    </Badge>
  )
}
