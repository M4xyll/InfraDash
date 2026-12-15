import {
  Activity,
  Archive,
  Bot,
  HardDrive,
  Server,
  ShieldAlert,
  type LucideIcon,
} from 'lucide-react'
import { useId } from 'react'
import { useTranslation } from 'react-i18next'

import type { NotificationEvent } from '@/api/types'
import { Button } from '@/components/ui/Button'
import { Checkbox } from '@/components/ui/Checkbox'
import { cn } from '@/lib/cn'

import {
  ALL_EVENTS,
  EVENT_GROUPS,
  eventKey,
  selectionState,
  setEvents,
  toggleEvent,
  type EventGroupId,
} from '../lib/events'

const GROUP_ICONS: Record<EventGroupId, LucideIcon> = {
  assets: Server,
  monitors: Activity,
  agents: Bot,
  ddos: ShieldAlert,
  storage: HardDrive,
  backups: Archive,
}

export interface EventPickerProps {
  value: readonly NotificationEvent[]
  onChange: (events: NotificationEvent[]) => void
  onBlur?: () => void
  disabled?: boolean
  invalid?: boolean
  /** Id of the error message, for aria-describedby. */
  errorId?: string
}

/** Event subscriptions as grouped checkboxes, with group and global "select all". */
export function EventPicker({
  value,
  onChange,
  onBlur,
  disabled,
  invalid,
  errorId,
}: EventPickerProps) {
  const { t } = useTranslation('notifications')
  const uid = useId()
  const all = selectionState(value, ALL_EVENTS)
  return (
    <div
      className={cn(
        'flex flex-col gap-3 rounded-lg border bg-surface-2/30 p-3',
        invalid ? 'border-down/60' : 'border-line-subtle',
      )}
      onBlur={onBlur}
    >
      <div className="flex flex-wrap items-center justify-between gap-2">
        <span className="numeric text-xs text-fg-subtle" aria-live="polite">
          {t('events.selected', { count: value.length, total: ALL_EVENTS.length })}
        </span>
        <Button
          size="xs"
          variant="ghost"
          disabled={disabled}
          onClick={() => onChange(setEvents(value, ALL_EVENTS, all !== true))}
        >
          {all === true ? t('events.clearAll') : t('events.selectAll')}
        </Button>
      </div>
      <div className="grid gap-2.5 sm:grid-cols-2" aria-describedby={errorId}>
        {EVENT_GROUPS.map((group) => {
          const Icon = GROUP_ICONS[group.id]
          const state = selectionState(value, group.events)
          const legendId = `${uid}-${group.id}`
          return (
            <fieldset
              key={group.id}
              aria-labelledby={legendId}
              disabled={disabled}
              className="flex flex-col gap-2 rounded-md border border-line-subtle bg-surface-1 p-3"
            >
              <div className="flex items-center gap-2">
                <Icon className="size-3.5 text-fg-subtle" aria-hidden />
                <span id={legendId} className="flex-1 text-xs font-semibold text-fg">
                  {t(`events.groups.${group.id}`)}
                </span>
                {group.events.length > 1 ? (
                  <Checkbox
                    checked={state}
                    aria-label={t('events.selectGroup', {
                      group: t(`events.groups.${group.id}`),
                    })}
                    onCheckedChange={() => onChange(setEvents(value, group.events, state !== true))}
                  />
                ) : null}
              </div>
              <div className="flex flex-col gap-2 pl-5.5">
                {group.events.map((event) => (
                  <Checkbox
                    key={event}
                    checked={value.includes(event)}
                    onCheckedChange={() => onChange(toggleEvent(value, event))}
                    label={t(`events.names.${eventKey(event)}`)}
                    description={t(`events.descriptions.${eventKey(event)}`)}
                  />
                ))}
              </div>
            </fieldset>
          )
        })}
      </div>
    </div>
  )
}
