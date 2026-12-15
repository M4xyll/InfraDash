import { ShieldAlert } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import type { DDoSEvent } from '@/api/types'
import { AssetLink } from '@/components/data/AssetLink'
import { IPAddress } from '@/components/data/IPAddress'
import { KeyValueGrid } from '@/components/data/KeyValueGrid'
import { StatusBadge } from '@/components/data/StatusBadge'
import { Bitrate, Num } from '@/components/data/Units'
import { CodeBlock } from '@/components/ui/CodeBlock'
import { ErrorState } from '@/components/ui/ErrorState'
import { Sheet, SheetContent } from '@/components/ui/Sheet'
import { SkeletonText } from '@/components/ui/Skeleton'
import { formatDateTime } from '@/lib/format'

import { useDdosEvent } from '../api'
import { formatDetails } from '../lib/details'
import { EventDuration } from './EventDuration'
import { ProviderType } from './ProviderType'

export interface EventDetailSheetProps {
  /** Event id from the URL; kept while closing so the content stays put. */
  eventId: string | null
  open: boolean
  onOpenChange: (open: boolean) => void
}

/** Every field of a DDoS event and the provider's raw details. */
export function EventDetailSheet({ eventId, open, onOpenChange }: EventDetailSheetProps) {
  const { t } = useTranslation('ddos')
  const query = useDdosEvent(eventId)
  const event = query.data
  return (
    <Sheet open={open} onOpenChange={onOpenChange}>
      <SheetContent
        size="lg"
        icon={<ShieldAlert />}
        title={event ? t('detail.title', { ip: event.ip }) : t('detail.loading')}
        description={event ? <StatusBadge kind="ddos" status={event.status} /> : undefined}
      >
        {event ? (
          <EventDetail event={event} />
        ) : query.isError ? (
          <ErrorState error={query.error} onRetry={() => void query.refetch()} size="compact" />
        ) : (
          <SkeletonText lines={6} />
        )}
      </SheetContent>
    </Sheet>
  )
}

function EventDetail({ event }: { event: DDoSEvent }) {
  const { t } = useTranslation('ddos')
  const details = formatDetails(event.details)
  return (
    <div className="flex flex-col gap-6">
      <KeyValueGrid
        items={[
          { label: t('events.ip'), value: <IPAddress value={event.ip} /> },
          {
            label: t('events.asset'),
            value: event.asset ? <AssetLink asset={event.asset} /> : null,
          },
          { label: t('events.vector'), value: event.vector || null, wide: true },
          { label: t('events.peakBps'), value: <Bitrate bps={event.peak_bps} /> },
          {
            label: t('events.peakPps'),
            value:
              event.peak_pps === null ? null : (
                <>
                  <Num value={event.peak_pps} /> {t('units.pps')}
                </>
              ),
          },
          { label: t('events.started'), value: formatDateTime(event.started_at) },
          {
            label: t('events.ended'),
            value: event.ended_at ? formatDateTime(event.ended_at) : t('detail.ongoing'),
          },
          { label: t('events.duration'), value: <EventDuration event={event} /> },
          {
            label: t('events.provider'),
            value: (
              <span>
                {event.integration.name}{' '}
                <span className="text-fg-subtle">
                  (<ProviderType type={event.integration.type} />)
                </span>
              </span>
            ),
          },
          {
            label: t('detail.externalId'),
            value: event.external_id || null,
            mono: true,
            copy: event.external_id || undefined,
            wide: true,
          },
          { label: t('detail.id'), value: event.id, mono: true, copy: event.id, wide: true },
        ]}
      />
      <div className="flex flex-col gap-2">
        <h3 className="text-sm font-semibold text-fg">{t('detail.details')}</h3>
        {details ? (
          <CodeBlock
            code={details}
            wrap={false}
            className="max-h-96 overflow-auto"
            copyLabel={t('detail.copyDetails')}
          />
        ) : (
          <p className="text-sm text-fg-subtle">{t('detail.noDetails')}</p>
        )}
      </div>
    </div>
  )
}
