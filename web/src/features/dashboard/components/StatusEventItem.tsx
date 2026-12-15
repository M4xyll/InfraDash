import { ArrowRight } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'

import type { StatusEvent } from '@/api/types'
import { AssetIcon } from '@/components/data/AssetIcon'
import { StatusDot } from '@/components/data/StatusDot'
import { TimeAgo } from '@/components/data/TimeAgo'
import { cn } from '@/lib/cn'
import { statusLabelKey, statusTone, TONE_CLASSES, type StatusKind } from '@/lib/status'

/** One status transition on the timeline: subject, "from → to", reason and when. */
export function StatusEventItem({ event: e, linkable }: { event: StatusEvent; linkable: boolean }) {
  const { t } = useTranslation('dashboard')
  const kind: StatusKind = e.asset ? 'asset' : 'monitor'
  const toTone = statusTone(kind, e.to_status)
  const label = (status: string) => t(statusLabelKey(kind, status), { defaultValue: status })
  const subject = e.asset ? (
    linkable ? (
      <Link
        to={`/assets/${e.asset.id}`}
        className="inline-flex min-w-0 items-center gap-1.5 rounded-xs font-medium text-fg transition-colors hover:text-accent-ink"
      >
        <AssetIcon kind={e.asset.kind} size="sm" className="shrink-0 text-fg-subtle" />
        <span className="truncate">{e.asset.name}</span>
      </Link>
    ) : (
      <span className="inline-flex min-w-0 items-center gap-1.5 font-medium text-fg">
        <AssetIcon kind={e.asset.kind} size="sm" className="shrink-0 text-fg-subtle" />
        <span className="truncate">{e.asset.name}</span>
      </span>
    )
  ) : (
    <span className="truncate font-medium text-fg">
      {t('events.monitor', { name: e.monitor?.name ?? '' })}
    </span>
  )

  return (
    <li className="relative grid grid-cols-[auto_minmax(0,1fr)_auto] gap-x-3 pb-4 last:pb-0">
      <span className="relative z-raised mt-1 grid size-4 place-items-center rounded-full bg-surface-1">
        <StatusDot tone={toTone} size="sm" pulse={false} />
      </span>
      <div className="flex min-w-0 flex-col gap-0.5">
        <div className="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-0.5 text-sm">
          {subject}
          <span className="inline-flex items-center gap-1 text-xs">
            <span className="text-fg-subtle">{label(e.from_status)}</span>
            <ArrowRight aria-label={t('events.to')} className="size-3 text-fg-faint" />
            <span className={cn('font-medium', TONE_CLASSES[toTone].text)}>
              {label(e.to_status)}
            </span>
          </span>
        </div>
        {e.reason ? <p className="truncate text-xs text-fg-subtle">{e.reason}</p> : null}
      </div>
      <TimeAgo date={e.occurred_at} className="text-xs text-fg-subtle" />
    </li>
  )
}
