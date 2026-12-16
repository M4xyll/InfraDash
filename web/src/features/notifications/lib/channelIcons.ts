import { Hash, Mail, MessagesSquare, Send, Webhook, type LucideIcon } from 'lucide-react'

import type { NotificationType } from '@/api/types'

/** Icon per channel type (generic glyphs: brand logos are not part of the design system). */
export const CHANNEL_ICONS: Record<NotificationType, LucideIcon> = {
  webhook: Webhook,
  discord: MessagesSquare,
  slack: Hash,
  telegram: Send,
  email: Mail,
}
