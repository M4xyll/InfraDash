import { useTranslation } from 'react-i18next'

import { StatusDot } from '@/components/data/StatusDot'
import { TimeAgo } from '@/components/data/TimeAgo'
import { useRealtimeStatus } from '@/lib/realtime'

/** "● Live · 5 s ago" while the socket is open, "Reconnecting" otherwise. */
export function LiveIndicator({ updatedAt }: { updatedAt: string | null | undefined }) {
  const { t } = useTranslation('bandwidth')
  const state = useRealtimeStatus()
  const open = state === 'open'
  return (
    <span className="inline-flex items-center gap-1.5 text-xs text-fg-subtle" aria-live="polite">
      <StatusDot tone={open ? 'up' : 'unknown'} size="sm" pulse={open} />
      <span className={open ? 'font-medium text-fg-muted' : undefined}>
        {open ? t('live.live') : t('live.reconnecting')}
      </span>
      {updatedAt ? (
        <>
          <span aria-hidden className="text-fg-faint">
            ·
          </span>
          <TimeAgo date={updatedAt} />
        </>
      ) : null}
    </span>
  )
}
