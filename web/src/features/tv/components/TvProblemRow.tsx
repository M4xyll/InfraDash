import { useTranslation } from 'react-i18next'

import type { OverviewProblem } from '@/api/types'
import { AssetIcon } from '@/components/data/AssetIcon'
import { StatusDot } from '@/components/data/StatusDot'
import { LiveDuration } from '@/features/dashboard/components/LiveDuration'
import { cn } from '@/lib/cn'
import { TONE_CLASSES } from '@/lib/status'

/** Height of a row, in rem (used by the pager to know how many fit). */
export const TV_ROW_REM = 5.4

/** One problem on the wall: name, reason, place, status word and a ticking duration. */
export function TvProblemRow({ problem: p }: { problem: OverviewProblem }) {
  const { t } = useTranslation('tv')
  const tone = p.status === 'down' ? 'down' : 'degraded'
  const where = [p.parent_name, p.location_name].filter(Boolean).join(' · ')
  const detail = [p.status_reason, where].filter(Boolean).join(' — ')
  return (
    <li
      className={cn(
        'flex h-[5.4rem] items-center gap-[1.1rem] rounded-[0.8rem] border px-[1.2rem]',
        tone === 'down' ? 'border-down/35 bg-down-soft' : 'border-degraded/30 bg-degraded-soft',
      )}
    >
      <StatusDot status={p.status} className="size-[1rem]" />
      <div className="flex min-w-0 flex-1 flex-col gap-[0.2rem]">
        <p className="flex min-w-0 items-center gap-[0.6rem] text-[1.6rem] leading-tight font-semibold text-fg">
          <AssetIcon kind={p.kind} className="size-[1.25rem] shrink-0 text-fg-subtle" />
          <span className="truncate">{p.name}</span>
        </p>
        <p className="truncate text-[1.1rem] text-fg-muted">{detail || t('problems.noReason')}</p>
      </div>
      <div className="flex shrink-0 flex-col items-end gap-[0.2rem]">
        <span
          className={cn(
            'text-[0.95rem] font-semibold tracking-[0.14em] uppercase',
            TONE_CLASSES[tone].text,
          )}
        >
          {t(`common:status.asset.${p.status}`)}
        </span>
        <LiveDuration
          since={p.status_changed_at}
          className={cn('text-[1.6rem] font-semibold', TONE_CLASSES[tone].text)}
        />
      </div>
    </li>
  )
}
