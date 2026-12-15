import { CircleCheck, Siren } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import type { StatusProblem } from '@/api/types'
import { AssetLink } from '@/components/data/AssetLink'
import { StatusBadge } from '@/components/data/StatusBadge'
import { Card, CardHeader } from '@/components/ui/Card'
import { ErrorState } from '@/components/ui/ErrorState'
import { Skeleton } from '@/components/ui/Skeleton'
import { formatDuration, toDate } from '@/lib/format'
import { useNow } from '@/lib/hooks/useNow'

export interface ProblemsCardProps {
  problems: readonly StatusProblem[] | undefined
  loading: boolean
  error: unknown
  onRetry: () => void
}

/** Assets down or degraded, longest first, with how long they have been so. */
export function ProblemsCard({ problems, loading, error, onRetry }: ProblemsCardProps) {
  const { t } = useTranslation('monitoring')
  const count = problems?.length ?? 0
  return (
    <Card>
      <CardHeader
        icon={<Siren className={count > 0 ? 'text-down' : undefined} />}
        title={t('problems.title')}
        description={
          loading || error
            ? t('problems.description')
            : count > 0
              ? t('problems.count', { count })
              : t('problems.description')
        }
      />
      {error ? (
        <ErrorState error={error} onRetry={onRetry} size="compact" />
      ) : loading ? (
        <ul className="divide-y divide-line-subtle" aria-hidden>
          {[0, 1].map((i) => (
            <li key={i} className="flex items-center gap-3 px-4 py-3">
              <Skeleton className="h-5 w-16" />
              <Skeleton className="h-4 w-40" />
              <Skeleton className="ml-auto h-4 w-16" />
            </li>
          ))}
        </ul>
      ) : count === 0 ? (
        <div className="flex items-center gap-3 px-4 py-4">
          <span className="grid size-8 place-items-center rounded-md bg-up-soft text-up">
            <CircleCheck className="size-4" aria-hidden />
          </span>
          <div className="min-w-0">
            <p className="text-sm font-medium text-fg">{t('problems.none')}</p>
            <p className="text-xs text-fg-subtle">{t('problems.noneHint')}</p>
          </div>
        </div>
      ) : (
        <ul className="max-h-80 divide-y divide-line-subtle overflow-y-auto">
          {problems?.map((p) => (
            <ProblemRow key={p.id} problem={p} />
          ))}
        </ul>
      )}
    </Card>
  )
}

function ProblemRow({ problem }: { problem: StatusProblem }) {
  const { t } = useTranslation('monitoring')
  const now = useNow(15_000)
  // Keeps the duration ticking between refetches.
  const since = toDate(problem.status_changed_at)
  const seconds = since
    ? Math.max(problem.duration_seconds, (now - since.getTime()) / 1000)
    : problem.duration_seconds
  return (
    <li className="flex flex-wrap items-center gap-x-3 gap-y-1 px-4 py-2.5 sm:flex-nowrap">
      <StatusBadge status={problem.status} className="shrink-0" />
      <div className="flex min-w-0 flex-1 flex-col">
        <AssetLink asset={problem} status={false} />
        <span className="truncate text-xs text-fg-subtle">
          {problem.status_reason || t('problems.noReason')}
          {problem.location ? ` · ${problem.location.name}` : ''}
        </span>
      </div>
      <span className="shrink-0 text-xs text-fg-subtle">
        {t('problems.since', { duration: formatDuration(seconds) })}
      </span>
    </li>
  )
}
