import { Plug } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Tooltip } from '@/components/ui/Tooltip'
import { cn } from '@/lib/cn'

/** Agent connection mark of a server/VM (nothing when it has no agent). */
export function AgentIndicator({ online }: { online: boolean | null }) {
  const { t } = useTranslation('topology')
  if (online === null) return null
  const label = online ? t('node.agentOnline') : t('node.agentOffline')
  return (
    <Tooltip content={label} side="top">
      <span
        role="img"
        aria-label={label}
        className={cn(
          'relative grid size-6 shrink-0 place-items-center rounded-md border border-line bg-surface-2',
          online ? 'text-up' : 'text-fg-faint',
        )}
      >
        <Plug aria-hidden className="size-3.5" />
        <span
          aria-hidden
          className={cn(
            'absolute -top-0.5 -right-0.5 size-2 rounded-full border-2 border-surface-1',
            online ? 'bg-up-solid' : 'bg-down-solid',
          )}
        />
      </span>
    </Tooltip>
  )
}
