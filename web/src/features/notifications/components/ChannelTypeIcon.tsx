import { Webhook } from 'lucide-react'

import type { NotificationType } from '@/api/types'
import { cn } from '@/lib/cn'

import { CHANNEL_ICONS } from '../lib/channelIcons'

export interface ChannelTypeIconProps {
  type: NotificationType
  size?: 'sm' | 'md'
  className?: string
}

/** Square tile with the icon of a channel type (decorative). */
export function ChannelTypeIcon({ type, size = 'md', className }: ChannelTypeIconProps) {
  // Types added by a newer server fall back to the webhook glyph.
  const Icon = CHANNEL_ICONS[type] ?? Webhook
  return (
    <span
      aria-hidden
      className={cn(
        'grid shrink-0 place-items-center rounded-md border border-line bg-surface-2 text-accent-ink shadow-highlight',
        size === 'sm' ? 'size-7 [&_svg]:size-3.5' : 'size-9 [&_svg]:size-4.5',
        className,
      )}
    >
      <Icon />
    </span>
  )
}
