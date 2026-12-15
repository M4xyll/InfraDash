import { useTranslation } from 'react-i18next'

import { cn } from '@/lib/cn'
import { formatDuration } from '@/lib/format'
import { useNow } from '@/lib/hooks/useNow'

import type { TvConnection } from '../hooks/useTvConnection'

/** Data older than this reads as stale (two missed refreshes plus slack). */
const STALE_AFTER_S = 90

const TONES: Record<TvConnection, { dot: string; text: string; blink?: boolean }> = {
  live: { dot: 'bg-up-solid', text: 'text-up' },
  connecting: { dot: 'bg-degraded-solid', text: 'text-degraded', blink: true },
  reconnecting: { dot: 'bg-degraded-solid', text: 'text-degraded', blink: true },
  polling: { dot: 'bg-unknown-solid', text: 'text-fg-muted' },
  offline: { dot: 'bg-down-solid', text: 'text-down', blink: true },
}

/** Connection state and the age of the data, so nobody trusts a frozen screen. */
export function TvConnectionBadge({
  state,
  updatedAt,
}: {
  state: TvConnection
  /** Epoch ms of the last successful overview refresh (0 = never). */
  updatedAt: number
}) {
  const { t } = useTranslation('tv')
  const now = useNow(1_000)
  const age = updatedAt > 0 ? Math.max(0, Math.round((now - updatedAt) / 1000)) : null
  const stale = age !== null && age > STALE_AFTER_S
  const tone = TONES[state]
  return (
    <div className="flex items-center gap-[1.1rem] text-[1.05rem]" role="status">
      <span
        className={cn(
          'inline-flex items-center gap-[0.55rem] rounded-full border border-line bg-surface-2/70 px-[0.9rem] py-[0.35rem] font-semibold tracking-[0.12em] uppercase',
          tone.text,
        )}
      >
        <span aria-hidden className="relative flex size-[0.6rem]">
          {state === 'live' ? (
            <span className="absolute inset-0 animate-ping rounded-full bg-up-solid opacity-50 [animation-duration:2.4s] motion-reduce:hidden" />
          ) : null}
          <span
            className={cn(
              'relative size-full rounded-full',
              tone.dot,
              tone.blink && 'animate-blink',
            )}
          />
        </span>
        {t(`connection.${state}`)}
      </span>
      {age !== null ? (
        <span className={cn('numeric', stale ? 'font-medium text-degraded' : 'text-fg-subtle')}>
          {t('updated', { value: formatDuration(age, { parts: 1 }) })}
        </span>
      ) : null}
    </div>
  )
}
