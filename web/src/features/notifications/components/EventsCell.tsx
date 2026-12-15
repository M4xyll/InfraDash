import { useTranslation } from 'react-i18next'

import type { NotificationChannel } from '@/api/types'
import { Tooltip } from '@/components/ui/Tooltip'

import { eventKey, normalizeEvents } from '../lib/events'

export interface EventsCellProps {
  channel: NotificationChannel
  onOpen: (channel: NotificationChannel) => void
}

/**
 * Number of subscribed events. Hover or focus lists them; activating it
 * opens the channel, where the full selection is shown and editable.
 */
export function EventsCell({ channel, onOpen }: EventsCellProps) {
  const { t } = useTranslation('notifications')
  const names = normalizeEvents(channel.events).map((e) => t(`events.names.${eventKey(e)}`))
  return (
    <Tooltip content={names.length > 0 ? names.join(', ') : t('table.noEvents')}>
      <button
        type="button"
        onClick={() => onOpen(channel)}
        className="rounded-xs numeric whitespace-nowrap text-fg-muted underline decoration-line-strong decoration-dotted underline-offset-4 transition-colors hover:text-fg"
      >
        {t('table.eventsCount', { count: channel.events.length })}
      </button>
    </Tooltip>
  )
}
