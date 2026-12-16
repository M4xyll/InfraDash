import {
  Container,
  DatabaseBackup,
  Disc3,
  HardDrive,
  Layers,
  Puzzle,
  type LucideIcon,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Badge } from '@/components/ui/Badge'
import { cn } from '@/lib/cn'
import { EMPTY_VALUE } from '@/lib/format'

import { sortCapabilities } from '../lib/agentState'

const ICONS: Record<string, LucideIcon> = {
  docker: Container,
  proxmox: Layers,
  pbs: DatabaseBackup,
  smart: Disc3,
  zfs: HardDrive,
}

/** What the agent detected on its host: Docker, Proxmox VE, ZFS (and future ones). */
export function CapabilityBadges({
  capabilities,
  className,
}: {
  capabilities: readonly string[]
  className?: string
}) {
  const { t } = useTranslation('agents')
  if (capabilities.length === 0) return <span className="text-fg-faint">{EMPTY_VALUE}</span>
  return (
    <span className={cn('flex flex-wrap items-center gap-1', className)}>
      {sortCapabilities(capabilities).map((cap) => {
        const Icon = ICONS[cap] ?? Puzzle
        return (
          <Badge key={cap} tone={ICONS[cap] ? 'accent' : 'neutral'} icon={<Icon />}>
            {t(`capabilities.${cap}`, { defaultValue: cap })}
          </Badge>
        )
      })}
    </span>
  )
}
