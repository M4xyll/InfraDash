import { Volume2, VolumeX } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { LogoMark } from '@/components/brand/LogoMark'

import type { ChimeState } from '../hooks/useChime'
import type { TvConnection } from '../hooks/useTvConnection'
import { TvClock } from './TvClock'
import { TvConnectionBadge } from './TvConnectionBadge'

export interface TvHeaderProps {
  instance: string
  connection: TvConnection
  updatedAt: number
  sound: ChimeState
}

/** Instance name, connection and freshness, sound state and the wall clock. */
export function TvHeader({ instance, connection, updatedAt, sound }: TvHeaderProps) {
  const { t } = useTranslation('tv')
  return (
    <header className="flex flex-wrap items-center justify-between gap-x-[2rem] gap-y-[1rem]">
      <div className="flex min-w-0 items-center gap-[1.4rem]">
        <LogoMark size={40} className="size-[2.75rem] text-fg-muted" />
        <div className="min-w-0">
          <h1 className="truncate text-[2rem] leading-tight font-display text-fg">{instance}</h1>
          <p className="text-[0.95rem] tracking-[0.18em] text-fg-subtle uppercase">
            {t('tv.subtitle')}
          </p>
        </div>
      </div>
      <div className="ml-auto flex flex-wrap items-center justify-end gap-x-[2rem] gap-y-[0.6rem]">
        <TvConnectionBadge state={connection} updatedAt={updatedAt} />
        {sound !== 'off' ? (
          <span
            className="flex items-center gap-[0.5rem] text-[1rem] text-fg-subtle"
            title={t(`sound.${sound}`)}
          >
            {sound === 'ready' ? (
              <Volume2 aria-hidden className="size-[1.3rem]" />
            ) : (
              <VolumeX aria-hidden className="size-[1.3rem] text-degraded" />
            )}
            <span className={sound === 'blocked' ? 'text-degraded' : 'sr-only'}>
              {t(`sound.${sound}`)}
            </span>
          </span>
        ) : null}
        <TvClock />
      </div>
    </header>
  )
}
