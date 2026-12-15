import { TriangleAlert } from 'lucide-react'
import { AnimatePresence, motion } from 'motion/react'
import { useMemo, useRef } from 'react'
import { useTranslation } from 'react-i18next'

import type { OverviewProblem } from '@/api/types'
import { Skeleton } from '@/components/ui/Skeleton'
import { sortProblems, type FleetHealth } from '@/features/dashboard/lib/fleet'
import { cn } from '@/lib/cn'
import { formatNumber } from '@/lib/format'

import { useRotation } from '../hooks/useRotation'
import { useRowsThatFit } from '../hooks/useRowsThatFit'
import { pageCount, pageItems } from '../lib/paging'
import { TvAllClear } from './TvAllClear'
import { TV_ROW_REM, TvProblemRow } from './TvProblemRow'
import { TvLabel, TvPanel } from './TvPanel'

const GAP_REM = 0.7
const PAGE_MS = 10_000

/** Problems, worst first; rotates through pages when they do not all fit. */
export function ProblemsBoard({
  problems,
  health,
  className,
}: {
  problems: readonly OverviewProblem[] | undefined
  /**
   * Picks the calm state when no problem is listed: all-clear only when every
   * asset is up, an invitation to add assets when there are none.
   */
  health: FleetHealth | null
  className?: string
}) {
  const { t } = useTranslation('tv')
  const sorted = useMemo(() => (problems ? sortProblems(problems) : []), [problems])
  const listRef = useRef<HTMLDivElement>(null)
  const perPage = useRowsThatFit(listRef, TV_ROW_REM, GAP_REM)
  const pages = pageCount(sorted.length, perPage)
  const page = useRotation(pages, PAGE_MS)
  const items = pageItems(sorted, page, perPage)
  const down = sorted.some((p) => p.status === 'down')

  return (
    <TvPanel className={cn('gap-[1rem]', className)}>
      <div className="flex items-center justify-between gap-[1rem]">
        <TvLabel>
          <TriangleAlert aria-hidden />
          {t('problems.title')}
        </TvLabel>
        <div className="flex items-center gap-[1rem]">
          {pages > 1 ? (
            <span className="numeric text-[1rem] text-fg-subtle">
              {t('problems.page', { page: page + 1, pages })}
            </span>
          ) : null}
          {sorted.length > 0 ? (
            <span
              className={cn(
                'rounded-full px-[0.8rem] py-[0.15rem] numeric text-[1.2rem] font-semibold',
                down ? 'bg-down-soft text-down' : 'bg-degraded-soft text-degraded',
              )}
            >
              {formatNumber(sorted.length)}
            </span>
          ) : null}
        </div>
      </div>
      <div ref={listRef} className="relative min-h-0 flex-1">
        {!problems ? (
          <div className="flex flex-col gap-[0.7rem]">
            {[0, 1, 2].map((i) => (
              <Skeleton key={i} className="h-[5.4rem] w-full rounded-[0.8rem]" />
            ))}
          </div>
        ) : sorted.length === 0 ? (
          <TvAllClear
            state={health === 'empty' ? 'empty' : health === 'operational' ? 'clear' : 'partial'}
          />
        ) : (
          <AnimatePresence mode="wait" initial={false}>
            <motion.ul
              key={page}
              className="flex flex-col gap-[0.7rem]"
              initial={{ opacity: 0, y: 12 }}
              animate={{ opacity: 1, y: 0 }}
              exit={{ opacity: 0, y: -12 }}
              transition={{ duration: 0.45, ease: [0.22, 1, 0.36, 1] }}
            >
              {items.map((p) => (
                <TvProblemRow key={p.id} problem={p} />
              ))}
            </motion.ul>
          </AnimatePresence>
        )}
      </div>
      {pages > 1 ? (
        <div aria-hidden className="h-[0.25rem] overflow-hidden rounded-full bg-surface-3">
          <motion.div
            key={page}
            className="h-full origin-left rounded-full bg-fg-faint"
            initial={{ scaleX: 0 }}
            animate={{ scaleX: 1 }}
            transition={{ duration: PAGE_MS / 1000, ease: 'linear' }}
          />
        </div>
      ) : null}
    </TvPanel>
  )
}
