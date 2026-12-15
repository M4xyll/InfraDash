import type { ReactNode } from 'react'

import type { AssetStatus } from '@/api/types'
import { cn } from '@/lib/cn'

import { STATUS_STYLES, toneOf } from '../../lib/statusStyles'

const sizes = {
  sm: 'size-7 rounded-md [&_svg]:size-3.5',
  md: 'size-9 rounded-md [&_svg]:size-4',
  lg: 'size-11 rounded-lg [&_svg]:size-5',
}

/**
 * Icon tile wrapped in a status-coloured ring; a down node's ring breathes
 * outward (disabled with reduced motion). Decorative: the node also renders
 * a StatusDot and a text label.
 */
export function StatusTile({
  status,
  size = 'md',
  children,
}: {
  status: AssetStatus | null
  size?: keyof typeof sizes
  children: ReactNode
}) {
  const tone = toneOf(status)
  return (
    <span
      aria-hidden
      className={cn(
        'grid shrink-0 place-items-center border border-line bg-surface-2 text-fg-muted',
        'ring-2 ring-offset-2 ring-offset-surface-1 transition-[box-shadow] duration-300',
        STATUS_STYLES[tone].ring,
        status === 'down' && 'topo-pulse',
        sizes[size],
      )}
    >
      {children}
    </span>
  )
}
