import { useTranslation } from 'react-i18next'

import { AssetIcon } from '@/components/data/AssetIcon'
import { StatusDot } from '@/components/data/StatusDot'
import { Skeleton } from '@/components/ui/Skeleton'
import { StatusStackBar } from '@/features/dashboard/components/StatusStackBar'
import type { KindComposition } from '@/features/dashboard/lib/composition'
import { assetVerdict, type NotUpStatus } from '@/lib/assetVerdict'
import { cn } from '@/lib/cn'
import { formatNumber } from '@/lib/format'
import { statusTone, TONE_CLASSES } from '@/lib/status'

import { TvLabel, TvPanel } from './TvPanel'

/**
 * Huge "up / total" counter of one asset kind with every non-up status spelled
 * out: "All up" only when the whole kind is up (assetVerdict).
 */
export function KindCounter({
  row,
  kind,
}: {
  row: KindComposition | null
  kind: KindComposition['kind']
}) {
  const { t } = useTranslation('tv')
  const verdict = row ? assetVerdict(row.counts, row.total, { exact: row.exact }) : null
  const worst = verdict?.kind === 'notAllUp' ? verdict.worst.status : null
  // Unknown, maintenance and monitoring-off are the estimated part of an inexact split.
  const estimated = (s: NotUpStatus) =>
    !row?.exact && (s === 'unknown' || s === 'maintenance' || s === 'monitoring_off')

  return (
    <TvPanel className="gap-[0.9rem]">
      {worst ? (
        <span
          aria-hidden
          className={cn(
            'absolute top-[1.1rem] bottom-[1.1rem] left-0 w-[0.25rem] rounded-r-full',
            TONE_CLASSES[statusTone('asset', worst)].solid,
          )}
        />
      ) : null}
      <TvLabel>
        <AssetIcon kind={kind} className="size-[1.15rem]" />
        {t(`kinds.${kind}`)}
      </TvLabel>
      {!row ? (
        <Skeleton className="h-[5rem] w-2/3" />
      ) : (
        <>
          {/* A paragraph cannot be named (ARIA), so the big "7/10" is hidden
              from screen readers and read as a sentence instead. */}
          <p className="flex items-baseline gap-[0.4rem] leading-none">
            <span className="sr-only">
              {t('counter.aria', { up: row.counts.up, total: row.total })}
            </span>
            {!row.exact ? (
              <span aria-hidden className="text-[2.4rem] text-fg-subtle">
                ≈
              </span>
            ) : null}
            <span aria-hidden className="text-[5.2rem] font-display tracking-tight text-fg">
              {formatNumber(row.counts.up)}
            </span>
            <span aria-hidden className="text-[2.4rem] font-display text-fg-subtle">
              /{formatNumber(row.total)}
            </span>
          </p>
          <StatusStackBar
            counts={row.counts}
            size="md"
            label={t(`kinds.${kind}`)}
            className="h-[0.5rem]"
          />
          <p className="flex min-h-[1.6rem] flex-wrap items-center gap-x-[1.1rem] gap-y-[0.2rem] text-[1.2rem]">
            {!verdict || verdict.kind === 'empty' ? (
              <span className="text-fg-faint">{t('counter.none')}</span>
            ) : verdict.kind === 'allUp' ? (
              <span className="flex items-center gap-[0.5rem] text-up">
                <StatusDot status="up" className="size-[0.7rem]" />
                {t('counter.allUp')}
              </span>
            ) : verdict.kind === 'noOutage' ? (
              <span className="text-fg-muted">{t('counter.noOutage')}</span>
            ) : (
              verdict.parts.map((p) => (
                <span
                  key={p.status}
                  className={cn(
                    'flex items-center gap-[0.5rem] font-semibold',
                    TONE_CLASSES[statusTone('asset', p.status)].text,
                  )}
                >
                  <StatusDot status={p.status} className="size-[0.7rem]" />
                  {t(`counter.${p.status}`, {
                    count: p.count,
                    formatted: `${estimated(p.status) ? '≈ ' : ''}${formatNumber(p.count)}`,
                  })}
                </span>
              ))
            )}
          </p>
        </>
      )}
    </TvPanel>
  )
}
