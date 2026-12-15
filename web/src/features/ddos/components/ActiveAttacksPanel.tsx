import { ShieldCheck, Siren } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import type { DDoSEvent } from '@/api/types'
import { IPAddress } from '@/components/data/IPAddress'
import { TimeAgo } from '@/components/data/TimeAgo'
import { ErrorState } from '@/components/ui/ErrorState'
import { Skeleton } from '@/components/ui/Skeleton'

import { ActiveAttackRow } from './ActiveAttackRow'

export interface ActiveAttacksPanelProps {
  events: readonly DDoSEvent[] | undefined
  lastAttack: DDoSEvent | null | undefined
  loading: boolean
  error: unknown
  onRetry: () => void
  onOpen: (event: DDoSEvent) => void
}

/**
 * Ongoing attacks in an alert panel; when there is none, a calm line with
 * the last attack so the page still answers "when did it last happen?".
 */
export function ActiveAttacksPanel({
  events,
  lastAttack,
  loading,
  error,
  onRetry,
  onOpen,
}: ActiveAttacksPanelProps) {
  const { t } = useTranslation('ddos')
  if (error && !events) {
    return (
      <div className="panel">
        <ErrorState error={error} onRetry={onRetry} size="compact" />
      </div>
    )
  }
  if (loading && !events) return <Skeleton className="h-16 w-full rounded-lg" />
  if (!events || events.length === 0) {
    return (
      <div className="flex flex-wrap items-center gap-3 panel px-4 py-3">
        <span className="grid size-8 place-items-center rounded-md bg-up-soft text-up">
          <ShieldCheck className="size-4" aria-hidden />
        </span>
        <div className="min-w-0 flex-1">
          <p className="text-sm font-medium text-fg">{t('active.none')}</p>
          <p className="flex flex-wrap items-center gap-x-1 text-xs text-fg-subtle">
            {lastAttack ? (
              <>
                {t('active.lastAttack')} <TimeAgo date={lastAttack.started_at} />
                <span aria-hidden>·</span>
                <IPAddress value={lastAttack.ip} copyable={false} />
              </>
            ) : (
              t('active.neverAttacked')
            )}
          </p>
        </div>
      </div>
    )
  }
  return (
    <section
      aria-labelledby="ddos-active"
      className="overflow-hidden rounded-lg border border-down/40 bg-down-soft shadow-sm"
    >
      <header className="flex items-center gap-2.5 border-b border-down/25 px-4 py-2.5">
        <span className="relative grid size-7 place-items-center rounded-md bg-down-solid text-bg">
          <Siren className="size-4" aria-hidden />
        </span>
        {/* The heading doubles as a live region: it changes only when the count does. */}
        <h2 id="ddos-active" aria-live="assertive" className="text-md font-semibold text-fg">
          {t('active.title', { count: events.length })}
        </h2>
      </header>
      <ul className="divide-y divide-down/15">
        {events.map((event) => (
          <ActiveAttackRow key={event.id} event={event} onOpen={onOpen} />
        ))}
      </ul>
    </section>
  )
}
