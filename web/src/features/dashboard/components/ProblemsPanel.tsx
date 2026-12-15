import { Plus, TriangleAlert } from 'lucide-react'
import { AnimatePresence, motion } from 'motion/react'
import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'

import type { OverviewProblem } from '@/api/types'
import { Badge } from '@/components/ui/Badge'
import { Button } from '@/components/ui/Button'
import { Card, CardHeader } from '@/components/ui/Card'
import { EmptyState } from '@/components/ui/EmptyState'
import { Skeleton } from '@/components/ui/Skeleton'
import { cn } from '@/lib/cn'
import { usePermission } from '@/lib/hooks/usePermission'
import { PERMISSIONS } from '@/lib/permissions'

import { useLinkIf } from '../hooks/useLinkIf'
import { sortProblems, type FleetSummary } from '../lib/fleet'
import { AllClear } from './AllClear'
import { PanelLink } from './PanelLink'
import { ProblemRow } from './ProblemRow'

export interface ProblemsPanelProps {
  problems: readonly OverviewProblem[] | undefined
  fleet: FleetSummary | null
  className?: string
}

/** Down and degraded assets, worst and longest first, with live durations. */
export function ProblemsPanel({ problems, fleet, className }: ProblemsPanelProps) {
  const { t } = useTranslation('dashboard')
  const linkable = usePermission(PERMISSIONS.assetsRead)
  const canAdd = usePermission(PERMISSIONS.assetsWrite)
  const monitoring = useLinkIf(PERMISSIONS.monitoringRead, '/monitoring')
  const sorted = useMemo(() => (problems ? sortProblems(problems) : []), [problems])
  const down = sorted.filter((p) => p.status === 'down').length

  return (
    <Card className={cn('overflow-hidden', className)}>
      <CardHeader
        icon={<TriangleAlert />}
        title={t('problems.title')}
        description={t('problems.description')}
        actions={
          <>
            {sorted.length > 0 ? (
              <Badge tone={down > 0 ? 'down' : 'degraded'} className="numeric">
                {sorted.length}
              </Badge>
            ) : null}
            <PanelLink to={monitoring}>{t('problems.viewAll')}</PanelLink>
          </>
        }
      />
      {!problems || !fleet ? (
        <div className="flex flex-col gap-4 p-4" aria-busy>
          {[0, 1, 2].map((i) => (
            <div key={i} className="flex items-center gap-3">
              <Skeleton className="size-2 rounded-full" />
              <div className="flex flex-1 flex-col gap-1.5">
                <Skeleton className="h-3.5 w-2/5" />
                <Skeleton className="h-3 w-3/5" />
              </div>
              <Skeleton className="h-5 w-14" />
            </div>
          ))}
        </div>
      ) : sorted.length === 0 ? (
        fleet.health === 'empty' ? (
          <EmptyState
            size="compact"
            title={t('problems.empty.title')}
            description={t('problems.empty.description')}
            action={
              canAdd ? (
                <Button asChild variant="primary" size="sm">
                  <Link to="/servers?create=1">
                    <Plus aria-hidden />
                    {t('actions.addServer.title')}
                  </Link>
                </Button>
              ) : null
            }
          />
        ) : (
          <AllClear fleet={fleet} />
        )
      ) : (
        <ul
          className="max-h-[28rem] divide-y divide-line-subtle overflow-y-auto"
          aria-live="polite"
        >
          <AnimatePresence initial={false}>
            {sorted.map((p) => (
              <motion.li
                key={p.id}
                layout="position"
                initial={{ opacity: 0, y: -6 }}
                animate={{ opacity: 1, y: 0 }}
                exit={{ opacity: 0 }}
                transition={{ duration: 0.22, ease: [0.22, 1, 0.36, 1] }}
              >
                <ProblemRow problem={p} linkable={linkable} />
              </motion.li>
            ))}
          </AnimatePresence>
        </ul>
      )}
    </Card>
  )
}
