import { Plug } from 'lucide-react'
import { useCallback, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useSearchParams } from 'react-router'

import type { DDoSEvent } from '@/api/types'
import { Can } from '@/components/auth/Can'
import { Button } from '@/components/ui/Button'
import { ErrorState } from '@/components/ui/ErrorState'
import { PageHeader } from '@/components/ui/PageHeader'
import { parseId } from '@/features/monitoring/lib/filters'
import { PERMISSIONS } from '@/lib/permissions'

import { useDdosEvents, useDdosSummary } from '../api'
import { ActiveAttacksPanel } from '../components/ActiveAttacksPanel'
import { ConnectProviderEmpty } from '../components/ConnectProviderEmpty'
import { DdosKpis } from '../components/DdosKpis'
import { EventDetailSheet } from '../components/EventDetailSheet'
import { EventsSection } from '../components/EventsSection'
import { ProtectedIpsSection } from '../components/ProtectedIpsSection'
import { ProvidersCard } from '../components/ProvidersCard'
import { TimelineCard } from '../components/TimelineCard'
import { useDdosLiveUpdates } from '../hooks/useDdosLiveUpdates'

/** /ddos: ongoing attacks, 30-day history, events and protected IPs. */
export function DdosPage() {
  const { t } = useTranslation('ddos')
  const summary = useDdosSummary()
  const active = useDdosEvents({ status: 'active', limit: 100, offset: 0 })
  useDdosLiveUpdates()

  const [searchParams, setSearchParams] = useSearchParams()
  // Ids from the URL end up in an API path: only well-formed ones are used.
  const eventParam = parseId(searchParams.get('event'))
  // Kept after closing so the sheet keeps its content while sliding out.
  const [shownId, setShownId] = useState<string | null>(eventParam)
  if (eventParam && eventParam !== shownId) setShownId(eventParam)
  const setEvent = useCallback(
    (id: string | null) =>
      setSearchParams((prev) => {
        const p = new URLSearchParams(prev)
        if (id) p.set('event', id)
        else p.delete('event')
        return p
      }),
    [setSearchParams],
  )
  const open = (event: DDoSEvent) => setEvent(event.id)

  const s = summary.data
  const unconfigured =
    s !== undefined && s.providers.length === 0 && s.attacks_30d === 0 && s.protected_ips === 0

  return (
    <>
      <PageHeader
        title={t('ddos.title')}
        description={t('ddos.description')}
        actions={
          // The first-run empty state carries its own call to action.
          unconfigured ? null : (
            <Can perm={PERMISSIONS.integrationsRead}>
              <Button asChild>
                <Link to="/integrations">
                  <Plug aria-hidden />
                  {t('providers.manage')}
                </Link>
              </Button>
            </Can>
          )
        }
      />
      {summary.isError && !s ? (
        <div className="panel">
          <ErrorState error={summary.error} onRetry={() => void summary.refetch()} />
        </div>
      ) : unconfigured ? (
        <ConnectProviderEmpty />
      ) : (
        <div className="flex flex-col gap-8">
          <div className="flex flex-col gap-4">
            <DdosKpis summary={s} loading={summary.isPending} />
            <ActiveAttacksPanel
              events={active.data?.items}
              lastAttack={s?.last_attack}
              loading={active.isPending}
              error={active.error}
              onRetry={() => void active.refetch()}
              onOpen={open}
            />
          </div>
          <div className="grid gap-4 xl:grid-cols-[minmax(0,2fr)_minmax(0,1fr)]">
            <TimelineCard summary={s} loading={summary.isPending} />
            <ProvidersCard providers={s?.providers} loading={summary.isPending} />
          </div>
          <EventsSection providers={s?.providers ?? []} selectedId={eventParam} onOpen={open} />
          <ProtectedIpsSection providers={s?.providers ?? []} />
        </div>
      )}
      <EventDetailSheet
        eventId={shownId}
        open={eventParam !== null}
        onOpenChange={(next) => {
          if (!next) setEvent(null)
        }}
      />
    </>
  )
}
