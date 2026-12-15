import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import type { DDoSEvent } from '@/api/types'
import { AssetLink } from '@/components/data/AssetLink'
import type { DataTableColumn } from '@/components/data/DataTable'
import { IPAddress } from '@/components/data/IPAddress'
import { StatusBadge } from '@/components/data/StatusBadge'
import { StatusDot } from '@/components/data/StatusDot'
import { TimeAgo } from '@/components/data/TimeAgo'
import { Bitrate, Num } from '@/components/data/Units'
import { EMPTY_VALUE, formatDateTime } from '@/lib/format'
import { statusLabelKey } from '@/lib/status'

import { EventDuration } from './EventDuration'

/**
 * Columns of the DDoS events table (newest first, server-side pages).
 * The target cell also carries the vector, and the peak cell both peaks,
 * so the table fits a laptop screen without horizontal scrolling.
 */
export function useEventColumns(): DataTableColumn<DDoSEvent>[] {
  const { t } = useTranslation('ddos')
  return useMemo(
    () => [
      {
        id: 'status',
        header: t('events.status'),
        width: '7rem',
        cell: (e) => <StatusBadge kind="ddos" status={e.status} />,
        hideBelow: 'sm',
      },
      {
        id: 'ip',
        header: t('events.target'),
        // Takes the remaining width; containment lets long IPv6 and vectors truncate.
        width: '100%',
        cell: (e) => (
          <div className="flex min-w-24 flex-col gap-0.5 [contain:inline-size]">
            <span className="flex min-w-0 items-center gap-1.5">
              {/* Phones have no status column: the dot (with its label) stands in. */}
              <StatusDot kind="ddos" status={e.status} size="sm" className="sm:hidden" />
              <span className="sr-only sm:hidden">{t(statusLabelKey('ddos', e.status))}</span>
              <IPAddress value={e.ip} />
            </span>
            <span className="truncate text-2xs text-fg-subtle" title={e.vector || undefined}>
              {e.vector || t('events.unknownVector')}
            </span>
          </div>
        ),
      },
      {
        id: 'asset',
        header: t('events.asset'),
        cell: (e) =>
          e.asset ? (
            <AssetLink asset={e.asset} className="max-w-44" />
          ) : (
            <span className="text-fg-faint">{EMPTY_VALUE}</span>
          ),
        hideBelow: 'md',
      },
      {
        id: 'peak',
        header: t('events.peak'),
        align: 'right',
        cell: (e) => (
          <div className="flex flex-col items-end gap-0.5 whitespace-nowrap">
            <Bitrate bps={e.peak_bps} />
            {e.peak_pps === null ? null : (
              <span className="text-2xs text-fg-subtle">
                <Num value={e.peak_pps} compact /> {t('units.pps')}
              </span>
            )}
          </div>
        ),
        hideBelow: 'sm',
      },
      {
        id: 'started',
        header: t('events.started'),
        cell: (e) => (
          <div className="flex flex-col gap-0.5">
            <span className="numeric whitespace-nowrap text-fg">
              {formatDateTime(e.started_at)}
            </span>
            <TimeAgo date={e.started_at} className="text-2xs text-fg-subtle" />
          </div>
        ),
        hideBelow: 'lg',
      },
      {
        id: 'duration',
        header: t('events.duration'),
        align: 'right',
        cell: (e) => <EventDuration event={e} />,
      },
      {
        id: 'provider',
        header: t('events.provider'),
        cell: (e) => (
          <span className="block max-w-40 truncate text-fg-muted" title={e.integration.name}>
            {e.integration.name}
          </span>
        ),
        hideBelow: 'xl',
      },
    ],
    [t],
  )
}
