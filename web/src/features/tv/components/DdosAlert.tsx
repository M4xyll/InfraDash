import { ShieldAlert } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import type { DDoSEvent } from '@/api/types'
import { LiveDuration } from '@/features/dashboard/components/LiveDuration'
import { EMPTY_VALUE, formatBitrate, formatNumber } from '@/lib/format'

const SHOWN = 2

/** Attacks in progress: impossible to miss, with the target and the peak rates. */
export function DdosAlert({ active, events }: { active: number; events: readonly DDoSEvent[] }) {
  const { t } = useTranslation('tv')
  return (
    <section
      role="alert"
      className="relative isolate flex flex-col gap-[0.9rem] overflow-hidden rounded-[1.1rem] border-2 border-down/60 bg-[linear-gradient(135deg,var(--c-down-soft),transparent_85%)] p-[1.3rem] shadow-[0_0_2.5rem_-0.6rem_var(--c-down-solid)]"
    >
      <span
        aria-hidden
        className="absolute inset-0 -z-10 animate-[blink_2.6s_ease-in-out_infinite] bg-[radial-gradient(80%_100%_at_0%_0%,var(--c-down-soft),transparent)] motion-reduce:animate-none"
      />
      <p className="flex items-center gap-[0.8rem] text-[1.7rem] leading-none font-display tracking-[0.04em] text-down uppercase">
        <ShieldAlert aria-hidden className="size-[2rem]" strokeWidth={2} />
        {t('ddos.alert', { count: active, formatted: formatNumber(active) })}
      </p>
      <ul className="flex flex-col gap-[0.6rem]">
        {events.slice(0, SHOWN).map((e) => (
          <li
            key={e.id}
            className="flex items-center justify-between gap-[1rem] rounded-[0.7rem] bg-bg/40 px-[1rem] py-[0.6rem]"
          >
            <div className="min-w-0">
              <p className="truncate font-mono text-[1.45rem] text-fg">{e.ip}</p>
              <p className="truncate text-[1.05rem] text-fg-muted">
                {[e.asset?.name, e.vector].filter(Boolean).join(' · ') || EMPTY_VALUE}
              </p>
            </div>
            <div className="flex shrink-0 flex-col items-end">
              <span className="numeric text-[1.6rem] font-semibold text-fg">
                {formatBitrate(e.peak_bps)}
              </span>
              <span className="flex items-center gap-[0.6rem] numeric text-[1rem] text-fg-subtle">
                {e.peak_pps !== null
                  ? t('ddos.pps', { value: formatNumber(e.peak_pps, { compact: true }) })
                  : null}
                <LiveDuration since={e.started_at} className="font-medium text-down" />
              </span>
            </div>
          </li>
        ))}
      </ul>
      {events.length > SHOWN ? (
        <p className="text-[1rem] text-fg-muted">
          {t('ddos.more', { count: events.length - SHOWN })}
        </p>
      ) : null}
    </section>
  )
}
