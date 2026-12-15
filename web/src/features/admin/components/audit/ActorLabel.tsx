import { Bot, Cpu, KeyRound, RadioTower, UserRound, type LucideIcon } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import type { AuditActorType } from '@/api/types'
import { cn } from '@/lib/cn'

const ICONS: Record<AuditActorType, LucideIcon> = {
  user: UserRound,
  api_token: KeyRound,
  agent: RadioTower,
  system: Cpu,
  anonymous: Bot,
}

/** Who acted: icon by actor type, label, and the type as a hint. */
export function ActorLabel({
  type,
  label,
  className,
}: {
  type: AuditActorType
  label: string
  className?: string
}) {
  const { t } = useTranslation('admin')
  const Icon = ICONS[type] ?? Bot
  const typeLabel = t(`audit.actorTypes.${type}`, { defaultValue: type })
  return (
    <span className={cn('flex min-w-0 items-center gap-2', className)}>
      <span
        className="grid size-6 shrink-0 place-items-center rounded-full border border-line bg-surface-2 text-fg-subtle"
        title={typeLabel}
      >
        <Icon className="size-3.5" aria-hidden />
      </span>
      <span className="flex min-w-0 flex-col">
        <span className="truncate text-fg">{label || typeLabel}</span>
        <span className="truncate text-2xs text-fg-subtle">{typeLabel}</span>
      </span>
    </span>
  )
}
