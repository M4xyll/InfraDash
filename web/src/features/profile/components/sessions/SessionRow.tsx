import {
  CircleHelp,
  LogOut,
  Monitor,
  Smartphone,
  Tablet,
  Terminal,
  type LucideIcon,
} from 'lucide-react'
import { memo, useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import type { Session } from '@/api/types'
import { TimeAgo } from '@/components/data/TimeAgo'
import { Badge } from '@/components/ui/Badge'
import { IconButton } from '@/components/ui/IconButton'
import { Tooltip } from '@/components/ui/Tooltip'
import { cn } from '@/lib/cn'
import { formatDateTime } from '@/lib/format'

import { deviceLabel, parseUserAgent, type DeviceKind } from '../../lib/userAgent'

const ICONS: Record<DeviceKind, LucideIcon> = {
  desktop: Monitor,
  mobile: Smartphone,
  tablet: Tablet,
  cli: Terminal,
  unknown: CircleHelp,
}

export interface SessionRowProps {
  session: Session
  /** Omitted for the current session (sign out from the user menu instead). */
  onRevoke?: (session: Session, label: string) => void
}

/** One signed-in device: friendly name, where from, since when, last activity. */
export const SessionRow = memo(function SessionRow({ session, onRevoke }: SessionRowProps) {
  const { t } = useTranslation('profile')
  const device = useMemo(() => parseUserAgent(session.user_agent), [session.user_agent])
  const { key, values } = deviceLabel(device)
  const label = t(key, values)
  const Icon = ICONS[device.kind]

  return (
    <li className="flex items-center gap-3 px-4 py-3">
      <span
        className={cn(
          'grid size-9 shrink-0 place-items-center rounded-md border [&_svg]:size-4',
          session.current
            ? 'border-accent-line bg-accent-soft text-accent-ink'
            : 'border-line bg-surface-2 text-fg-subtle',
        )}
        aria-hidden
      >
        <Icon />
      </span>
      <div className="flex min-w-0 flex-1 flex-col gap-0.5">
        <p className="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1">
          <Tooltip content={session.user_agent || null}>
            <span className="truncate font-medium text-fg">{label}</span>
          </Tooltip>
          {session.current ? (
            <Badge tone="accent" size="sm">
              {t('sessions.current')}
            </Badge>
          ) : null}
        </p>
        {/* Two short lines rather than one long one: separators never wrap to a line start. */}
        <p className="flex min-w-0 items-center gap-2 text-xs text-fg-subtle">
          {session.current ? (
            <span className="shrink-0 text-up">{t('sessions.activeNow')}</span>
          ) : (
            <span className="shrink-0">
              {t('sessions.lastSeen')} <TimeAgo date={session.last_seen_at} />
            </span>
          )}
          {session.ip ? (
            <>
              <span aria-hidden>·</span>
              <span className="truncate font-mono" title={session.ip}>
                {session.ip}
              </span>
            </>
          ) : null}
        </p>
        <p className="text-xs text-fg-subtle">
          {t('sessions.signedIn', { date: formatDateTime(session.created_at) })}
        </p>
      </div>
      {onRevoke && !session.current ? (
        <IconButton
          size="sm"
          icon={<LogOut />}
          label={t('sessions.revoke.label', { device: label })}
          onClick={() => onRevoke(session, label)}
          className="hover:not-disabled:text-down"
        />
      ) : null}
    </li>
  )
})
