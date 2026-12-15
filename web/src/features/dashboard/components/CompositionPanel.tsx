import { Layers } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import type { Overview } from '@/api/types'
import { Card, CardBody, CardHeader } from '@/components/ui/Card'
import { Skeleton } from '@/components/ui/Skeleton'
import { formatNumber } from '@/lib/format'
import { usePermission } from '@/lib/hooks/usePermission'
import { PERMISSIONS } from '@/lib/permissions'

import { useComposition } from '../hooks/useComposition'
import { CompositionRow } from './CompositionRow'

/** Servers, VMs and containers split by status. */
export function CompositionPanel({
  overview,
  className,
}: {
  overview: Overview | undefined
  className?: string
}) {
  const { t } = useTranslation('dashboard')
  const rows = useComposition(overview)
  const linkable = usePermission(PERMISSIONS.assetsRead)

  return (
    <Card className={className}>
      <CardHeader
        icon={<Layers />}
        title={t('composition.title')}
        description={
          overview
            ? t('composition.description', {
                count: overview.assets.total,
                formatted: formatNumber(overview.assets.total),
              })
            : t('composition.loading')
        }
      />
      <CardBody>
        {rows ? (
          <ul className="flex flex-col gap-5">
            {rows.map((row) => (
              <CompositionRow key={row.kind} row={row} linkable={linkable} />
            ))}
          </ul>
        ) : (
          <div className="flex flex-col gap-6" aria-busy>
            {[0, 1, 2].map((i) => (
              <div key={i} className="flex flex-col gap-2.5">
                <div className="flex justify-between">
                  <Skeleton className="h-4 w-28" />
                  <Skeleton className="h-4 w-16" />
                </div>
                <Skeleton className="h-2 w-full rounded-full" />
              </div>
            ))}
          </div>
        )}
      </CardBody>
    </Card>
  )
}
