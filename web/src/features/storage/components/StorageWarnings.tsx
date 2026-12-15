import { TriangleAlert } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'

import type { StorageSummary } from '@/api/types'
import { formatPercent } from '@/lib/format'

/** Banner listing the pools above the storage warning threshold. */
export function StorageWarnings({ warnings }: { warnings: StorageSummary['warnings'] }) {
  const { t } = useTranslation('storage')
  if (warnings.length === 0) return null
  const sorted = [...warnings].sort((a, b) => b.usage_pct - a.usage_pct)
  return (
    <section
      role="status"
      className="flex flex-col gap-2 rounded-lg border border-degraded/40 bg-degraded-soft px-4 py-3 sm:flex-row sm:items-start sm:gap-3"
    >
      <TriangleAlert aria-hidden className="size-4 shrink-0 text-degraded sm:mt-0.5" />
      <div className="min-w-0 flex-1">
        <h2 className="text-sm font-semibold text-fg">
          {t('warnings.title', { count: warnings.length })}
        </h2>
        <p className="text-xs text-fg-muted">{t('warnings.description')}</p>
        <ul className="mt-2 flex flex-wrap gap-1.5">
          {sorted.map((w) => (
            <li key={w.pool_id}>
              <Link
                to={`/storage/pools/${w.pool_id}`}
                className="inline-flex h-6 items-center gap-1.5 rounded-full border border-degraded/40 bg-surface-1 px-2.5 text-xs text-fg transition-colors hover:border-degraded"
              >
                <span className="font-medium">{w.name}</span>
                <span className={w.usage_pct >= 95 ? 'numeric text-down' : 'numeric text-degraded'}>
                  {formatPercent(w.usage_pct, { decimals: 0 })}
                </span>
              </Link>
            </li>
          ))}
        </ul>
      </div>
    </section>
  )
}
