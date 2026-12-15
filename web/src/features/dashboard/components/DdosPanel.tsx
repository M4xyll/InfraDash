import { ShieldAlert, ShieldCheck } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import type { Overview } from '@/api/types'
import { Badge } from '@/components/ui/Badge'
import { Card, CardBody, CardHeader } from '@/components/ui/Card'
import { Skeleton } from '@/components/ui/Skeleton'
import { cn } from '@/lib/cn'
import { usePermission } from '@/lib/hooks/usePermission'
import { PERMISSIONS } from '@/lib/permissions'

import { useLinkIf } from '../hooks/useLinkIf'
import { DdosEventRow } from './DdosEventRow'
import { PanelLink } from './PanelLink'

const MAX_EVENTS = 4

/** Ongoing attacks with their peaks, or a calm "no active attack". */
export function DdosPanel({
  overview,
  className,
}: {
  overview: Overview | undefined
  className?: string
}) {
  const { t } = useTranslation('dashboard')
  const linkable = usePermission(PERMISSIONS.assetsRead)
  const history = useLinkIf(PERMISSIONS.ddosRead, '/ddos')
  const ddos = overview?.ddos
  const events = ddos?.active_events ?? []
  const active = Math.max(ddos?.active ?? 0, events.length)

  return (
    <Card className={cn(active > 0 && 'border-down/40', className)}>
      {active > 0 ? (
        <span
          aria-hidden
          className="absolute top-3 bottom-3 left-0 w-0.5 rounded-r-full bg-down-solid"
        />
      ) : null}
      <CardHeader
        icon={active > 0 ? <ShieldAlert className="text-down" /> : <ShieldCheck />}
        title={t('ddos.title')}
        description={ddos ? t('ddos.last24h', { count: ddos.last_24h }) : t('ddos.description')}
        actions={
          <>
            {active > 0 ? (
              <Badge tone="down">{t('ddos.activeBadge', { count: active })}</Badge>
            ) : null}
            <PanelLink to={history}>{t('ddos.history')}</PanelLink>
          </>
        }
      />
      <CardBody className="flex flex-col">
        {!ddos ? (
          <Skeleton className="h-20 w-full" />
        ) : events.length > 0 ? (
          <ul className="flex flex-col gap-2" aria-live="polite">
            {events.slice(0, MAX_EVENTS).map((e) => (
              <DdosEventRow key={e.id} event={e} linkable={linkable} />
            ))}
            {events.length > MAX_EVENTS ? (
              <li className="text-xs text-fg-subtle">
                {t('ddos.more', { count: events.length - MAX_EVENTS })}
              </li>
            ) : null}
          </ul>
        ) : (
          <div className="flex h-full flex-col items-center justify-center gap-3 py-6 text-center">
            <span className="grid size-12 place-items-center rounded-full border border-up/25 bg-up-soft text-up">
              <ShieldCheck aria-hidden className="size-5" />
            </span>
            <div className="flex max-w-xs flex-col gap-1">
              <p className="text-sm font-medium text-fg">{t('ddos.calm.title')}</p>
              <p className="text-xs text-fg-subtle">{t('ddos.calm.description')}</p>
            </div>
          </div>
        )}
      </CardBody>
    </Card>
  )
}
