import { useTranslation } from 'react-i18next'

import type { DDoSEvent } from '@/api/types'
import { AssetLink } from '@/components/data/AssetLink'
import { IPAddress } from '@/components/data/IPAddress'
import { Bitrate, Num } from '@/components/data/Units'
import { Badge } from '@/components/ui/Badge'

import { LiveDuration } from './LiveDuration'

/** An ongoing attack: target, vector, peaks and how long it has lasted. */
export function DdosEventRow({ event: e, linkable }: { event: DDoSEvent; linkable: boolean }) {
  const { t } = useTranslation('dashboard')
  return (
    <li className="flex flex-col gap-2 rounded-md border border-down/25 bg-down-soft px-3 py-2.5">
      <div className="flex items-center justify-between gap-2">
        <span className="flex min-w-0 items-center gap-2">
          <span aria-hidden className="relative flex size-2 shrink-0">
            <span className="absolute inset-0 animate-pulse-ring rounded-full bg-down-solid motion-reduce:hidden" />
            <span className="relative size-2 rounded-full bg-down-solid" />
          </span>
          <IPAddress value={e.ip} className="min-w-0" />
        </span>
        <LiveDuration since={e.started_at} className="shrink-0 text-xs font-medium text-down" />
      </div>
      <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-fg-muted">
        {e.asset && linkable ? (
          <AssetLink asset={e.asset} status={false} className="text-xs" />
        ) : e.asset ? (
          <span className="font-medium text-fg">{e.asset.name}</span>
        ) : null}
        {e.vector ? <Badge tone="neutral">{e.vector}</Badge> : null}
        <span className="flex items-center gap-1">
          {t('ddos.peak')} <Bitrate bps={e.peak_bps} className="font-medium text-fg" />
        </span>
        {e.peak_pps !== null ? (
          <span className="flex items-center gap-1">
            <Num value={e.peak_pps} compact className="font-medium text-fg" /> {t('ddos.pps')}
          </span>
        ) : null}
      </div>
    </li>
  )
}
