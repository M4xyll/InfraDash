import { History } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import type { StatusEvent } from '@/api/types'
import { Card, CardBody, CardHeader } from '@/components/ui/Card'
import { EmptyState } from '@/components/ui/EmptyState'
import { SkeletonText } from '@/components/ui/Skeleton'
import { usePermission } from '@/lib/hooks/usePermission'
import { PERMISSIONS } from '@/lib/permissions'

import { useLinkIf } from '../hooks/useLinkIf'
import { PanelLink } from './PanelLink'
import { StatusEventItem } from './StatusEventItem'

/** The last status changes as a vertical timeline. */
export function RecentEventsPanel({
  events,
  className,
}: {
  events: readonly StatusEvent[] | undefined
  className?: string
}) {
  const { t } = useTranslation('dashboard')
  const linkable = usePermission(PERMISSIONS.assetsRead)
  const all = useLinkIf(PERMISSIONS.monitoringRead, '/monitoring/events')

  return (
    <Card className={className}>
      <CardHeader
        icon={<History />}
        title={t('events.title')}
        description={t('events.description')}
        actions={<PanelLink to={all}>{t('events.viewAll')}</PanelLink>}
      />
      <CardBody>
        {!events ? (
          <SkeletonText lines={5} />
        ) : events.length === 0 ? (
          <EmptyState
            size="compact"
            icon={<History />}
            title={t('events.empty.title')}
            description={t('events.empty.description')}
          />
        ) : (
          <ol className="relative before:absolute before:top-2 before:bottom-2 before:left-[7.5px] before:w-px before:bg-line">
            {events.map((e) => (
              <StatusEventItem key={e.id} event={e} linkable={linkable} />
            ))}
          </ol>
        )}
      </CardBody>
    </Card>
  )
}
