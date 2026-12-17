import { createElement } from 'react'
import { useTranslation } from 'react-i18next'

import type { EnergySourceType } from '@/api/types'
import { cn } from '@/lib/cn'

import { SOURCE_TYPE_ICONS } from '../lib/sourceTypes'

/** Icon and name of a power source type ("Redfish (BMC)"). */
export function SourceTypeLabel({
  type,
  className,
}: {
  type: EnergySourceType
  className?: string
}) {
  const { t } = useTranslation('energy')
  return (
    <span className={cn('inline-flex items-center gap-1.5 whitespace-nowrap', className)}>
      {createElement(SOURCE_TYPE_ICONS[type], {
        className: 'size-3.5 shrink-0 text-fg-subtle',
        'aria-hidden': true,
      })}
      {t(`sourceTypes.${type}.short`)}
    </span>
  )
}
