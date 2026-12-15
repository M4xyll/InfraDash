import { createElement } from 'react'
import { useTranslation } from 'react-i18next'

import type { PoolType } from '@/api/types'
import { Badge } from '@/components/ui/Badge'

import { POOL_TYPE_ICONS } from '../lib/poolTypes'

/** Pool type with its icon ("ZFS", "NFS share"...). */
export function PoolTypeBadge({ type }: { type: PoolType }) {
  const { t } = useTranslation('storage')
  return (
    <Badge variant="outline" icon={createElement(POOL_TYPE_ICONS[type], { 'aria-hidden': true })}>
      {t(`types.${type}`)}
    </Badge>
  )
}
