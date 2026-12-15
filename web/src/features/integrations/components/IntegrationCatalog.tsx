import { motion, useReducedMotion } from 'motion/react'
import { useId, useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import type { IntegrationType } from '@/api/types'
import { Skeleton } from '@/components/ui/Skeleton'

import { groupByCategory } from '../lib/catalog'

import { IntegrationTypeCard } from './IntegrationTypeCard'

export interface IntegrationCatalogProps {
  types: readonly IntegrationType[] | undefined
  counts: Record<string, number>
  loading?: boolean
  onSelect?: (type: IntegrationType) => void
  /** page: up to 4 columns; compact: 2 columns (inside a dialog). */
  columns?: 'page' | 'compact'
}

const GRID = {
  page: 'grid gap-3 sm:grid-cols-2 xl:grid-cols-3 2xl:grid-cols-4',
  compact: 'grid gap-3 sm:grid-cols-2',
} as const

/** Available integration types, grouped by category (Hypervisors, Anti-DDoS...). */
export function IntegrationCatalog({
  types,
  counts,
  loading,
  onSelect,
  columns = 'page',
}: IntegrationCatalogProps) {
  const { t } = useTranslation('integrations')
  const reduce = useReducedMotion()
  const uid = useId()
  const groups = useMemo(() => groupByCategory(types ?? []), [types])

  if (loading && !types) {
    return (
      <div className={GRID[columns]} aria-hidden>
        {Array.from({ length: 4 }, (_, i) => (
          <Skeleton key={i} className="h-32 rounded-lg" />
        ))}
      </div>
    )
  }

  return (
    <div className="flex flex-col gap-6">
      {groups.map((group) => (
        <section key={group.category} aria-labelledby={`${uid}-${group.category}`}>
          <h3
            id={`${uid}-${group.category}`}
            className="mb-2.5 text-xs font-semibold tracking-wide text-fg-subtle uppercase"
          >
            {t(`categories.${group.category}`, { defaultValue: group.category })}
          </h3>
          <ul className={GRID[columns]}>
            {group.types.map((type, i) => (
              <motion.li
                key={type.type}
                initial={reduce ? false : { opacity: 0, y: 6 }}
                animate={{ opacity: 1, y: 0 }}
                transition={{
                  duration: 0.2,
                  delay: Math.min(i, 6) * 0.03,
                  ease: [0.22, 1, 0.36, 1],
                }}
              >
                <IntegrationTypeCard
                  type={type}
                  configured={counts[type.type] ?? 0}
                  onSelect={onSelect}
                />
              </motion.li>
            ))}
          </ul>
        </section>
      ))}
    </div>
  )
}
