import type { NotificationEvent } from '@/api/types'

/** Event groups of the subscription picker, in display order. */
export const EVENT_GROUPS = [
  { id: 'assets', events: ['asset.down', 'asset.up', 'asset.degraded'] },
  { id: 'monitors', events: ['monitor.down', 'monitor.up'] },
  { id: 'agents', events: ['agent.offline', 'agent.online'] },
  { id: 'ddos', events: ['ddos.started', 'ddos.ended'] },
  { id: 'storage', events: ['storage.threshold'] },
  { id: 'backups', events: ['backup.failed'] },
] as const satisfies readonly { id: string; events: readonly NotificationEvent[] }[]

export type EventGroupId = (typeof EVENT_GROUPS)[number]['id']

/** Every subscribable event, in display order. */
export const ALL_EVENTS: readonly NotificationEvent[] = EVENT_GROUPS.flatMap((g) => g.events)

/** Sensible default for a new channel: what usually needs a human. */
export const DEFAULT_EVENTS: readonly NotificationEvent[] = [
  'asset.down',
  'asset.up',
  'monitor.down',
  'monitor.up',
  'agent.offline',
  'ddos.started',
  'storage.threshold',
  'backup.failed',
]

/** Selection state of a group of checkboxes. */
export type GroupState = boolean | 'indeterminate'

/** true when every event is selected, false when none, otherwise indeterminate. */
export function selectionState(
  selected: readonly NotificationEvent[],
  events: readonly NotificationEvent[],
): GroupState {
  const count = events.filter((e) => selected.includes(e)).length
  if (count === 0) return false
  return count === events.length ? true : 'indeterminate'
}

/**
 * Selects or clears a set of events; the result keeps the display order and
 * drops anything unknown, so the payload is stable.
 */
export function setEvents(
  selected: readonly NotificationEvent[],
  events: readonly NotificationEvent[],
  on: boolean,
): NotificationEvent[] {
  const next = new Set(selected)
  for (const e of events) {
    if (on) next.add(e)
    else next.delete(e)
  }
  return ALL_EVENTS.filter((e) => next.has(e))
}

/** Toggles one event. */
export function toggleEvent(
  selected: readonly NotificationEvent[],
  event: NotificationEvent,
): NotificationEvent[] {
  return setEvents(selected, [event], !selected.includes(event))
}

/** i18n key segment of an event ("asset.down" → "asset_down"): dots would nest keys. */
export function eventKey(event: NotificationEvent): string {
  return event.replace('.', '_')
}

/** Sorts and de-duplicates events from the API (unknown values are dropped). */
export function normalizeEvents(events: readonly string[]): NotificationEvent[] {
  const set = new Set(events)
  return ALL_EVENTS.filter((e) => set.has(e))
}
