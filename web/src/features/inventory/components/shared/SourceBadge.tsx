import { Bot, Boxes, PenLine } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import type { Source } from '@/api/types'
import { Badge } from '@/components/ui/Badge'
import { Tooltip } from '@/components/ui/Tooltip'

const ICONS = { manual: PenLine, agent: Bot, proxmox: Boxes } as const

export interface SourceBadgeProps {
  source: Source
  /** Runtime state reported by discovery (running, stopped, missing...). */
  discoveredState?: string
  className?: string
}

/** Where an asset record comes from: entered by hand, reported by an agent or synced from Proxmox. */
export function SourceBadge({ source, discoveredState, className }: SourceBadgeProps) {
  const { t } = useTranslation('inventory')
  const Icon = ICONS[source]
  const state = discoveredState?.trim()
  const missing = state === 'missing'
  return (
    <Tooltip content={t(`source.hint.${source}`)}>
      <Badge
        tone={missing ? 'degraded' : source === 'manual' ? 'neutral' : 'accent'}
        variant="outline"
        icon={<Icon />}
        className={className}
      >
        {state
          ? t('source.withState', {
              source: t(`source.${source}`),
              state: t(`discoveredState.${state}`, { defaultValue: state }),
            })
          : t(`source.${source}`)}
      </Badge>
    </Tooltip>
  )
}
