import { ArrowRight, TriangleAlert } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'

import { formatEnergy } from '../../lib/units'

/**
 * Energy consumed this month while no tariff applied (no tariff for the
 * server's location and no default tariff): it is in the kWh totals but in
 * no cost, so the costs shown are lower than reality.
 */
export function UncostedWarning({ kwh }: { kwh: number }) {
  const { t } = useTranslation('energy')
  if (!(kwh > 0)) return null
  return (
    <section
      role="status"
      className="flex flex-col gap-2 rounded-lg border border-degraded/40 bg-degraded-soft px-4 py-3 sm:flex-row sm:items-center sm:gap-3"
    >
      <TriangleAlert aria-hidden className="size-4 shrink-0 text-degraded" />
      <div className="min-w-0 flex-1">
        <h2 className="text-sm font-semibold text-fg">
          {t('uncosted.title', { energy: formatEnergy(kwh) })}
        </h2>
        <p className="text-xs text-fg-muted">{t('uncosted.description')}</p>
      </div>
      <Link
        to="/energy/tariffs"
        className="inline-flex shrink-0 items-center gap-1 rounded-xs text-sm font-medium text-accent-ink underline-offset-2 hover:underline"
      >
        {t('uncosted.action')}
        <ArrowRight className="size-3.5" aria-hidden />
      </Link>
    </section>
  )
}
