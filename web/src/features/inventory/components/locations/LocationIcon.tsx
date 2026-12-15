import { createElement } from 'react'

import type { LocationKind } from '@/api/types'
import { cn } from '@/lib/cn'

import { LOCATION_ICONS } from './locationIcons'

/** Location kind icon in a bordered tile. */
export function LocationIcon({
  kind,
  size = 'md',
  className,
}: {
  kind: LocationKind
  size?: 'sm' | 'md'
  className?: string
}) {
  return (
    <span
      className={cn(
        'grid shrink-0 place-items-center rounded-md border border-line bg-surface-2 text-fg-muted shadow-highlight',
        size === 'sm' ? 'size-6 [&_svg]:size-3.5' : 'size-9 [&_svg]:size-4',
        className,
      )}
    >
      {createElement(LOCATION_ICONS[kind], { 'aria-hidden': true })}
    </span>
  )
}
