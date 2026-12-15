import { CircleAlert } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import type { NotificationChannel } from '@/api/types'
import { Tooltip } from '@/components/ui/Tooltip'
import { EMPTY_VALUE } from '@/lib/format'

export interface LastErrorCellProps {
  channel: NotificationChannel
  onOpen: (channel: NotificationChannel) => void
}

/**
 * Last delivery error, truncated. The tooltip previews it; the channel sheet
 * (opened on activation) shows it in full.
 */
export function LastErrorCell({ channel, onOpen }: LastErrorCellProps) {
  const { t } = useTranslation('notifications')
  if (!channel.last_error) return <span className="text-fg-faint">{EMPTY_VALUE}</span>
  return (
    <Tooltip
      content={<span className="line-clamp-6 whitespace-pre-line">{channel.last_error}</span>}
    >
      <button
        type="button"
        onClick={() => onOpen(channel)}
        aria-label={t('table.lastErrorOf', { name: channel.name, error: channel.last_error })}
        className="flex max-w-64 items-center gap-1.5 rounded-xs text-left text-xs text-down hover:underline"
      >
        <CircleAlert className="size-3.5 shrink-0" aria-hidden />
        <span className="truncate">{channel.last_error}</span>
      </button>
    </Tooltip>
  )
}
