import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { Wrench } from 'lucide-react'

import type { OverviewProblem } from '@/api/types'
import { AssetIcon } from '@/components/data/AssetIcon'
import { StatusBadge } from '@/components/data/StatusBadge'
import { StatusDot } from '@/components/data/StatusDot'
import { IconButton } from '@/components/ui/IconButton'
import { notify } from '@/components/ui/toast'
import { cn } from '@/lib/cn'
import { usePermission } from '@/lib/hooks/usePermission'
import { PERMISSIONS } from '@/lib/permissions'

import { useDismissProblem } from '../api'
import { LiveDuration } from './LiveDuration'

export interface ProblemRowProps {
  problem: OverviewProblem
  /** Link the name to the asset page (assets:read). */
  linkable: boolean
}

/** One down or degraded asset: what, why, where, and for how long. */
export function ProblemRow({ problem: p, linkable }: ProblemRowProps) {
  const { t } = useTranslation('dashboard')
  const canWrite = usePermission(PERMISSIONS.assetsWrite)
  const dismiss = useDismissProblem()
  const where = [
    p.parent_name ? t('problems.on', { parent: p.parent_name }) : null,
    p.location_name,
  ].filter(Boolean)
  const name = (
    <span className="flex min-w-0 items-center gap-1.5">
      <AssetIcon kind={p.kind} size="sm" className="shrink-0 text-fg-subtle" />
      <span className="truncate font-medium">{p.name}</span>
    </span>
  )
  return (
    <div className="grid grid-cols-[auto_minmax(0,1fr)_auto] items-start gap-x-3 px-4 py-3">
      <StatusDot status={p.status} className="mt-1.5" />
      <div className="flex min-w-0 flex-col gap-0.5">
        {linkable ? (
          <Link
            to={`/assets/${p.id}`}
            className="min-w-0 rounded-xs text-fg transition-colors hover:text-accent-ink hover:underline hover:underline-offset-2"
          >
            {name}
          </Link>
        ) : (
          <span className="text-fg">{name}</span>
        )}
        <p className={cn('truncate text-xs', p.status_reason ? 'text-fg-muted' : 'text-fg-faint')}>
          {p.status_reason || t('problems.noReason')}
        </p>
        {where.length > 0 ? (
          <p className="truncate text-2xs text-fg-subtle">{where.join(' · ')}</p>
        ) : null}
      </div>
      <div className="flex flex-col items-end gap-1">
        <span className="flex items-center gap-1">
          <StatusBadge status={p.status} />
          {canWrite ? (
            <IconButton
              variant="ghost"
              size="xs"
              icon={<Wrench />}
              label={t('problems.dismiss')}
              disabled={dismiss.isPending}
              onClick={() =>
                dismiss.mutate(
                  { id: p.id },
                  {
                    onSuccess: () =>
                      notify.success(t('problems.dismissed', { name: p.name })),
                  },
                )
              }
            />
          ) : null}
        </span>
        <LiveDuration
          since={p.status_changed_at}
          className={cn('text-xs', p.status === 'down' ? 'text-down' : 'text-degraded')}
        />
      </div>
    </div>
  )
}
