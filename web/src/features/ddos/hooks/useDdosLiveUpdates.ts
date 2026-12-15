import { useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'

import type { DDoSEvent } from '@/api/types'
import { notify } from '@/components/ui/toast'
import { formatBitrate } from '@/lib/format'
import { useRealtimeEvent } from '@/lib/realtime'

import { ddosKeys } from '../api'

/**
 * While the DDoS page is open: write pushed events straight into the detail
 * cache (lists are refreshed by the global `ddos` invalidation) and announce
 * new and finished attacks.
 */
export function useDdosLiveUpdates(): void {
  const { t } = useTranslation('ddos')
  const queryClient = useQueryClient()
  useRealtimeEvent(
    'ddos',
    (message) => {
      const event = message.data as DDoSEvent
      if (!event || typeof event.id !== 'string') return
      queryClient.setQueryData(ddosKeys.event(event.id), event)
      if (message.event === 'ddos.event_started') {
        notify.warning(
          t('toast.started', { ip: event.ip }),
          event.vector || (event.peak_bps ? formatBitrate(event.peak_bps) : undefined),
        )
      } else if (message.event === 'ddos.event_ended') {
        notify.info(t('toast.ended', { ip: event.ip }))
      }
    },
    { event: ['ddos.event_started', 'ddos.event_updated', 'ddos.event_ended'] },
  )
}
