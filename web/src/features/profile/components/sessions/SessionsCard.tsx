import { LogOut, MonitorSmartphone } from 'lucide-react'
import { useCallback, useState } from 'react'
import { useTranslation } from 'react-i18next'

import type { Session } from '@/api/types'
import { Button } from '@/components/ui/Button'
import { Card, CardBody, CardHeader } from '@/components/ui/Card'
import { EmptyState } from '@/components/ui/EmptyState'
import { ErrorState } from '@/components/ui/ErrorState'
import { Skeleton } from '@/components/ui/Skeleton'

import { useSessions } from '../../api'
import { RevokeSessionDialog, type RevokeTarget } from './RevokeSessionDialog'
import { SessionRow } from './SessionRow'

/** Devices signed in to the account; any of them can be signed out remotely. */
export function SessionsCard({ className }: { className?: string }) {
  const { t } = useTranslation('profile')
  const sessions = useSessions()
  const [target, setTarget] = useState<RevokeTarget | null>(null)
  const [open, setOpen] = useState(false)

  const confirm = useCallback((next: RevokeTarget) => {
    setTarget(next)
    setOpen(true)
  }, [])
  const onRevoke = useCallback(
    (session: Session, label: string) => confirm({ kind: 'one', id: session.id, label }),
    [confirm],
  )
  const others = sessions.data?.filter((s) => !s.current) ?? []

  return (
    <Card flush className={className}>
      <CardHeader
        icon={<MonitorSmartphone />}
        title={t('sessions.title')}
        description={t('sessions.description')}
        actions={
          others.length > 0 ? (
            <Button
              size="sm"
              icon={<LogOut />}
              onClick={() => confirm({ kind: 'others', ids: others.map((s) => s.id) })}
            >
              <span className="max-sm:hidden">{t('sessions.revokeOthers.button')}</span>
              <span className="sm:hidden">{t('sessions.revokeOthers.buttonShort')}</span>
            </Button>
          ) : null
        }
      />
      <CardBody>
        {sessions.data ? (
          sessions.data.length > 0 ? (
            <ul
              aria-label={t('sessions.title')}
              className="divide-y divide-line-subtle"
              aria-busy={sessions.isFetching || undefined}
            >
              {sessions.data.map((session) => (
                <SessionRow key={session.id} session={session} onRevoke={onRevoke} />
              ))}
            </ul>
          ) : (
            <EmptyState
              size="compact"
              icon={<MonitorSmartphone />}
              title={t('sessions.empty.title')}
              description={t('sessions.empty.description')}
            />
          )
        ) : sessions.error ? (
          <ErrorState
            error={sessions.error}
            onRetry={() => void sessions.refetch()}
            size="compact"
            className="p-4"
          />
        ) : (
          <ul aria-busy aria-label={t('sessions.title')} className="divide-y divide-line-subtle">
            {[0, 1, 2].map((i) => (
              <li key={i} className="flex items-center gap-3 px-4 py-3">
                <Skeleton className="size-9 rounded-md" />
                <div className="flex flex-1 flex-col gap-1.5">
                  <Skeleton className="h-3.5 w-40" />
                  <Skeleton className="h-3 w-64 max-w-full" />
                </div>
              </li>
            ))}
          </ul>
        )}
      </CardBody>
      <RevokeSessionDialog open={open} onOpenChange={setOpen} target={target} />
    </Card>
  )
}
