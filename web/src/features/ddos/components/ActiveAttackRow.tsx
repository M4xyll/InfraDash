import { ChevronRight } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import type { DDoSEvent } from '@/api/types'
import { AssetLink } from '@/components/data/AssetLink'
import { IPAddress } from '@/components/data/IPAddress'
import { StatusDot } from '@/components/data/StatusDot'
import { Bitrate, Num } from '@/components/data/Units'
import { formatDuration } from '@/lib/format'
import { useNow } from '@/lib/hooks/useNow'

import { eventDurationSeconds } from '../lib/details'

/** One ongoing attack: target, vector, live duration, peaks, provider. */
export function ActiveAttackRow({
  event,
  onOpen,
}: {
  event: DDoSEvent
  onOpen: (event: DDoSEvent) => void
}) {
  const { t } = useTranslation('ddos')
  // One-second clock only for ongoing attacks: the duration visibly runs.
  const now = useNow(1_000)
  const duration = formatDuration(eventDurationSeconds(event, now), { parts: 3 })
  return (
    <li className="grid grid-cols-[minmax(0,1fr)_auto] items-center gap-x-4 gap-y-2 px-4 py-3 md:grid-cols-[minmax(0,1.4fr)_minmax(0,1fr)_auto_auto_auto]">
      <div className="flex min-w-0 items-center gap-2.5">
        <StatusDot tone="down" size="lg" />
        <div className="flex min-w-0 flex-col">
          <IPAddress value={event.ip} className="text-sm font-medium" />
          <span className="truncate text-xs text-fg-muted">
            {event.vector || t('events.unknownVector')}
          </span>
          {/* Phones: duration and peak live here (their columns start at md). */}
          <span className="flex flex-wrap items-baseline gap-x-2 text-xs md:hidden">
            <span className="numeric font-medium text-down">{duration}</span>
            {event.peak_bps !== null ? (
              <span className="text-fg-muted">
                {t('events.peak')} <Bitrate bps={event.peak_bps} />
              </span>
            ) : null}
          </span>
        </div>
      </div>
      <div className="hidden min-w-0 md:block">
        {event.asset ? (
          <AssetLink asset={event.asset} className="text-sm" />
        ) : (
          <span className="text-xs text-fg-subtle">{t('events.noAsset')}</span>
        )}
      </div>
      <dl className="hidden flex-col text-right text-xs md:flex">
        <dt className="text-fg-subtle">{t('events.duration')}</dt>
        <dd className="numeric font-medium text-fg">{duration}</dd>
      </dl>
      <dl className="hidden flex-col text-right text-xs md:flex">
        <dt className="text-fg-subtle">{t('events.peak')}</dt>
        <dd className="flex flex-col font-medium text-fg">
          <Bitrate bps={event.peak_bps} />
          <span className="text-fg-muted">
            <Num value={event.peak_pps} compact /> {t('units.pps')}
          </span>
        </dd>
      </dl>
      <button
        type="button"
        onClick={() => onOpen(event)}
        className="inline-flex items-center gap-1 rounded-sm px-1.5 py-1 text-xs font-medium text-fg-muted transition-colors hover:bg-down/10 hover:text-fg"
      >
        <span className="max-w-32 truncate">{event.integration.name}</span>
        <ChevronRight className="size-3.5" aria-hidden />
        <span className="sr-only">{t('events.openDetails', { ip: event.ip })}</span>
      </button>
    </li>
  )
}
