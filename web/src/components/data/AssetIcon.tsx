import { createElement } from 'react'
import { useTranslation } from 'react-i18next'

import type { AssetKind } from '@/api/types'
import { cn } from '@/lib/cn'

import { assetIconFor } from './assetIcons'

export interface AssetIconProps {
  kind: AssetKind
  subtype?: string
  /** 'plain' = icon only; 'tile' = icon in a bordered square (lists, headers). */
  variant?: 'plain' | 'tile'
  size?: 'sm' | 'md' | 'lg'
  className?: string
  /** Announce the kind to screen readers (default: decorative). */
  labelled?: boolean
}

const iconSizes = { sm: 'size-3.5', md: 'size-4', lg: 'size-5' }
const tileSizes = { sm: 'size-6', md: 'size-8', lg: 'size-10' }

/** Server / VM / container icon (subtype-aware: hypervisors, LXC). */
export function AssetIcon({
  kind,
  subtype,
  variant = 'plain',
  size = 'md',
  className,
  labelled,
}: AssetIconProps) {
  const { t } = useTranslation()
  const label = labelled ? t(`common:assetKind.${kind}`) : undefined
  // createElement: the icon component is looked up, not created, per render.
  const icon = createElement(assetIconFor(kind, subtype), {
    'aria-hidden': !label,
    'aria-label': label,
    role: label ? 'img' : undefined,
    // shrink-0: next to a long name in a flex row the icon must keep its size.
    className: cn(iconSizes[size], 'shrink-0', variant === 'plain' && className),
  })
  if (variant === 'plain') return icon
  return (
    <span
      className={cn(
        'grid shrink-0 place-items-center rounded-md border border-line bg-surface-2 text-fg-muted shadow-highlight',
        tileSizes[size],
        className,
      )}
    >
      {icon}
    </span>
  )
}
