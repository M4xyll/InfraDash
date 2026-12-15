import { Check, Minus } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { cn } from '@/lib/cn'

/**
 * What the problems board shows when nothing is down or degraded:
 * - `clear`: every asset is up, a calm green beacon with slow ripples;
 * - `partial`: some assets are unknown or in maintenance, a quiet slate badge
 *   (not all-clear, so no green);
 * - `empty`: no asset yet.
 */
export type TvCalmState = 'clear' | 'partial' | 'empty'

const TEXT = {
  clear: { title: 'problems.clearTitle', hint: 'problems.clearHint' },
  partial: { title: 'problems.partialTitle', hint: 'problems.partialHint' },
  empty: { title: 'problems.emptyTitle', hint: 'problems.emptyHint' },
} as const

export function TvAllClear({ state }: { state: TvCalmState }) {
  const { t } = useTranslation('tv')
  const partial = state === 'partial'
  const Icon = partial ? Minus : Check
  return (
    <div className="flex h-full flex-col items-center justify-center gap-[1.6rem] text-center">
      <div aria-hidden className="relative grid size-[9rem] place-items-center">
        {state === 'clear' ? (
          <>
            <span className="absolute inset-[2rem] animate-[pulse-ring_6s_var(--ease-out)_infinite] rounded-full bg-up-solid/30 motion-reduce:hidden" />
            <span className="absolute inset-[2rem] animate-[pulse-ring_6s_var(--ease-out)_3s_infinite] rounded-full bg-up-solid/30 motion-reduce:hidden" />
          </>
        ) : null}
        <span
          className={cn(
            'absolute inset-[1rem] rounded-full border',
            partial ? 'border-unknown/25 bg-unknown-soft' : 'border-up/25 bg-up-soft',
          )}
        />
        <span
          className={cn(
            'relative grid size-[4.5rem] place-items-center rounded-full text-bg',
            partial ? 'bg-unknown-solid' : 'bg-up-solid',
          )}
        >
          <Icon className="size-[2.2rem]" strokeWidth={3} />
        </span>
      </div>
      <div>
        <p className="text-[2rem] font-display text-fg">{t(TEXT[state].title)}</p>
        <p className="mt-[0.4rem] text-[1.25rem] text-fg-subtle">{t(TEXT[state].hint)}</p>
      </div>
    </div>
  )
}
