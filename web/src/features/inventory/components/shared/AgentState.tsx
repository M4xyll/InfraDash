import { useTranslation } from 'react-i18next'

import type { Asset } from '@/api/types'
import { StatusBadge } from '@/components/data/StatusBadge'
import { cn } from '@/lib/cn'

import { agentState } from '../../lib/format'

/** Agent state of an asset as a compact label (online / offline / revoked / none). */
export function AgentState({
  asset,
  variant = 'plain',
  className,
}: {
  asset: Pick<Asset, 'agent'>
  variant?: 'plain' | 'soft'
  className?: string
}) {
  const { t } = useTranslation('inventory')
  const state = agentState(asset)
  if (state === 'none') {
    return (
      <span className={cn('text-sm whitespace-nowrap text-fg-faint', className)}>
        {t('agent.none')}
      </span>
    )
  }
  return <StatusBadge kind="agent" status={state} variant={variant} className={className} />
}
