import {
  Cloud,
  Globe,
  Layers,
  ServerCog,
  ShieldAlert,
  Webhook,
  type LucideIcon,
} from 'lucide-react'

import type { IntegrationType } from '@/api/types'
import { cn } from '@/lib/cn'

import { typeVisual, type TypeVisual } from '../lib/catalog'

const ICONS: Record<TypeVisual, LucideIcon> = {
  proxmox: ServerCog,
  hypervisor: Layers,
  webhook: Webhook,
  http: Globe,
  ovh: Cloud,
  ddos: ShieldAlert,
}

export interface IntegrationTypeIconProps {
  type: Pick<IntegrationType, 'type' | 'category'>
  size?: 'sm' | 'md'
  className?: string
}

/** Square tile with the icon of an integration type (decorative). */
export function IntegrationTypeIcon({ type, size = 'md', className }: IntegrationTypeIconProps) {
  const Icon = ICONS[typeVisual(type)]
  return (
    <span
      aria-hidden
      className={cn(
        'grid shrink-0 place-items-center rounded-md border border-line bg-surface-2 text-fg-muted shadow-highlight',
        size === 'sm' ? 'size-7 [&_svg]:size-3.5' : 'size-9 [&_svg]:size-4.5',
        type.category === 'ddos' ? 'text-degraded' : 'text-accent-ink',
        className,
      )}
    >
      <Icon />
    </span>
  )
}
