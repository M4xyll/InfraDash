import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import type { SlotStatus, SubnetSlot } from '@/api/types'
import { cn } from '@/lib/cn'
import { formatNumber } from '@/lib/format'

import { SLOT_CELL_CLASSES, SLOT_STATUSES } from '../../lib/slotStyles'

/** Legend of the grid with the count of each state on the current page. */
export function GridLegend({ slots }: { slots: readonly SubnetSlot[] }) {
  const { t } = useTranslation('ipam')
  const counts = useMemo(() => {
    const map = new Map<SlotStatus, number>()
    for (const slot of slots) map.set(slot.status, (map.get(slot.status) ?? 0) + 1)
    return map
  }, [slots])

  return (
    <ul
      aria-label={t('grid.legend')}
      className="flex flex-wrap gap-x-4 gap-y-2 text-xs text-fg-muted"
    >
      {SLOT_STATUSES.map((status) => {
        const count = counts.get(status) ?? 0
        if (
          count === 0 &&
          (status === 'network' ||
            status === 'broadcast' ||
            status === 'gateway' ||
            status === 'not_ours')
        ) {
          return null
        }
        return (
          <li key={status} className={cn('flex items-center gap-1.5', count === 0 && 'opacity-60')}>
            <span
              aria-hidden
              className={cn('size-3 rounded-[3px] border', SLOT_CELL_CLASSES[status])}
            />
            {t(`common:status.ip.${status}`)}
            <span className="numeric text-fg-subtle">{formatNumber(count)}</span>
          </li>
        )
      })}
    </ul>
  )
}
