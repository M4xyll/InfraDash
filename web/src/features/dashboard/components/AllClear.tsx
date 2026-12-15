import { Check, Minus } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { formatNumber } from '@/lib/format'

import type { FleetSummary } from '../lib/fleet'

/**
 * Calm state of the problems panel. Every asset up: "all systems
 * operational", a green beacon with two slow, staggered ripples (hidden when
 * the user prefers reduced motion). Nothing down or degraded but some assets
 * unknown or in maintenance: a quiet slate badge instead, because that is not
 * all-clear.
 */
export function AllClear({ fleet }: { fleet: FleetSummary }) {
  const { t } = useTranslation('dashboard')
  const partial = fleet.health === 'partial'
  const notUp = fleet.total - fleet.up
  return (
    <div className="flex flex-1 flex-col items-center justify-center gap-4 px-6 py-10 text-center">
      {partial ? (
        <div aria-hidden className="relative grid size-16 place-items-center">
          <span className="absolute inset-1 rounded-full border border-unknown/25 bg-unknown-soft" />
          <span className="relative grid size-8 place-items-center rounded-full bg-unknown-solid text-bg shadow-sm">
            <Minus className="size-4" strokeWidth={3} />
          </span>
        </div>
      ) : (
        <div aria-hidden className="relative grid size-16 place-items-center">
          <span className="absolute inset-3 animate-[pulse-ring_4.8s_var(--ease-out)_infinite] rounded-full bg-up-solid/40 motion-reduce:hidden" />
          <span className="absolute inset-3 animate-[pulse-ring_4.8s_var(--ease-out)_2.4s_infinite] rounded-full bg-up-solid/40 motion-reduce:hidden" />
          <span className="absolute inset-1 rounded-full border border-up/25 bg-up-soft" />
          <span className="relative grid size-8 place-items-center rounded-full bg-up-solid text-bg shadow-sm">
            <Check className="size-4" strokeWidth={3} />
          </span>
        </div>
      )}
      <div className="flex max-w-xs flex-col gap-1">
        <h3 className="text-md font-semibold text-fg">
          {t(partial ? 'problems.partial.title' : 'problems.allClear.title')}
        </h3>
        <p className="text-sm text-fg-subtle">
          {partial
            ? t('problems.partial.description', { count: notUp, formatted: formatNumber(notUp) })
            : t('problems.allClear.description', {
                count: fleet.up,
                formatted: formatNumber(fleet.up),
              })}
        </p>
      </div>
    </div>
  )
}
