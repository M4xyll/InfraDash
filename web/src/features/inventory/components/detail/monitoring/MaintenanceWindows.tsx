import { CalendarClock, Plus, Trash2 } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Badge } from '@/components/ui/Badge'
import { Button } from '@/components/ui/Button'
import { Card, CardBody, CardHeader } from '@/components/ui/Card'
import { IconButton } from '@/components/ui/IconButton'
import { Input } from '@/components/ui/Input'
import { Label } from '@/components/ui/Label'
import { Switch } from '@/components/ui/Switch'
import { notify } from '@/components/ui/toast'
import { cn } from '@/lib/cn'

import {
  useAssetMaintenanceWindows,
  useCreateMaintenanceWindow,
  useDeleteMaintenanceWindow,
  useUpdateMaintenanceWindow,
} from '../../../relatedApi'

/** A window is active when now (UTC) falls inside its weekly range. */
function isActive(w: { weekdays: number[]; start_minute: number; duration_minutes: number }) {
  const now = new Date()
  const utc = new Date(now.getTime() + now.getTimezoneOffset() * 60_000)
  const day = utc.getUTCDay()
  const minute = utc.getUTCHours() * 60 + utc.getUTCMinutes()
  if (
    w.weekdays.includes(day) &&
    minute >= w.start_minute &&
    minute < w.start_minute + w.duration_minutes
  ) {
    return true
  }
  // A window that wraps past midnight also covers the early hours of the
  // following day.
  return (
    w.start_minute + w.duration_minutes > 1440 &&
    w.weekdays.includes((day + 6) % 7) &&
    minute + 1440 < w.start_minute + w.duration_minutes
  )
}

/** "585" → "09:45". */
function formatStart(minute: number) {
  return `${String(Math.floor(minute / 60)).padStart(2, '0')}:${String(minute % 60).padStart(2, '0')}`
}

function formatDays(weekdays: number[], t: (k: string) => string): string {
  if (weekdays.length === 7) return t('maintenance.everyDay')
  return weekdays.map((d) => t(`maintenance.days.${d}`)).join(', ')
}

/** Weekly maintenance windows of the asset: expected downtime, no alerts. */
export function MaintenanceWindows({ assetId }: { assetId: string }) {
  const { t } = useTranslation(['inventory', 'common'])
  const windows = useAssetMaintenanceWindows(assetId, { enabled: true })
  const create = useCreateMaintenanceWindow(assetId)
  const update = useUpdateMaintenanceWindow(assetId)
  const remove = useDeleteMaintenanceWindow(assetId)

  const [name, setName] = useState('')
  const [start, setStart] = useState('02:00')
  const [duration, setDuration] = useState(60)
  const [days, setDays] = useState<number[]>([1, 2, 3, 4, 5])
  const [error, setError] = useState('')

  const toggleDay = (d: number) =>
    setDays((cur) => (cur.includes(d) ? cur.filter((x) => x !== d) : [...cur, d].sort()))

  const submit = async () => {
    setError('')
    if (!name.trim()) {
      setError(t('maintenance.errors.name'))
      return
    }
    if (days.length === 0) {
      setError(t('maintenance.errors.days'))
      return
    }
    const [h, m] = start.split(':').map(Number)
    try {
      await create.mutateAsync({
        asset_id: assetId,
        name: name.trim(),
        weekdays: days,
        start_minute: (h || 0) * 60 + (m || 0),
        duration_minutes: duration,
      })
      notify.success(t('maintenance.created', { name: name.trim() }))
      setName('')
    } catch (err) {
      // Errors go to the form (the create mutation has errorToast: false).
      notify.error(err, t('maintenance.errors.generic'))
      setError(t('maintenance.errors.generic'))
    }
  }

  return (
    <Card>
      <CardHeader
        icon={<CalendarClock />}
        title={t('maintenance.title')}
        description={t('maintenance.description')}
      />
      <CardBody className="gap-3">
        {windows.isLoading ? (
          <p className="text-sm text-fg-subtle">{t('common:state.loading')}</p>
        ) : windows.isError ? (
          <div className="text-sm text-danger">
            {t('common:errors.unexpected')}
            <Button variant="ghost" onClick={() => void windows.refetch()}>
              {t('common:actions.retry')}
            </Button>
          </div>
        ) : (windows.data?.items ?? []).length === 0 ? (
          <p className="text-sm text-fg-subtle">{t('maintenance.empty')}</p>
        ) : (
          <ul className="divide-y divide-line">
            {windows.data?.items.map((w) => (
              <li key={w.id} className="flex items-center gap-3 py-2">
                <div className="min-w-0 flex-1">
                  <p className="flex items-center gap-2 text-sm font-medium text-fg">
                    <span className="truncate">{w.name}</span>
                    {w.enabled && isActive(w) ? (
                      <Badge tone="neutral">{t('maintenance.active')}</Badge>
                    ) : null}
                  </p>
                  <p className="truncate text-xs text-fg-subtle">
                    {formatDays(w.weekdays, (k) => t(k))} · {formatStart(w.start_minute)} UTC ·{' '}
                    {t('maintenance.duration', { count: w.duration_minutes })}
                  </p>
                </div>
                <Switch
                  size="sm"
                  checked={w.enabled}
                  aria-label={t('maintenance.enableAria', { name: w.name })}
                  onCheckedChange={(checked) =>
                    update.mutate(
                      { id: w.id, body: { enabled: checked } },
                      {
                        onSuccess: () =>
                          notify.success(
                            t(checked ? 'maintenance.enabledOn' : 'maintenance.enabledOff', {
                              name: w.name,
                            }),
                          ),
                      },
                    )
                  }
                />
                <IconButton
                  label={t('maintenance.deleteAria', { name: w.name })}
                  icon={<Trash2 />}
                  loading={remove.isPending && remove.variables === w.id}
                  onClick={() =>
                    remove.mutate(w.id, {
                      onSuccess: () => notify.success(t('maintenance.deleted', { name: w.name })),
                    })
                  }
                />
              </li>
            ))}
          </ul>
        )}

        <div className="rounded-lg border border-line bg-surface-2 p-3">
          <p className="mb-2 text-sm font-medium text-fg">{t('maintenance.addTitle')}</p>
          <div className="grid grid-cols-1 gap-3 sm:grid-cols-[1fr_auto_auto_auto] sm:items-end">
            <div className="min-w-0">
              <Label htmlFor="mw-name">{t('maintenance.name')}</Label>
              <Input
                id="mw-name"
                value={name}
                onChange={(e) => setName(e.target.value)}
                placeholder={t('maintenance.namePlaceholder')}
                maxLength={100}
                autoComplete="off"
              />
            </div>
            <div>
              <Label htmlFor="mw-start">{t('maintenance.start')}</Label>
              <Input
                id="mw-start"
                type="time"
                value={start}
                onChange={(e) => setStart(e.target.value)}
                className="w-28"
              />
            </div>
            <div>
              <Label htmlFor="mw-duration">{t('maintenance.durationLabel')}</Label>
              <Input
                id="mw-duration"
                type="number"
                min={1}
                max={1440}
                value={duration}
                onChange={(e) => setDuration(Number(e.target.value))}
                className="w-24"
              />
            </div>
            <Button icon={<Plus />} loading={create.isPending} onClick={() => void submit()}>
              {t('maintenance.add')}
            </Button>
          </div>
          <div className="mt-2 flex flex-wrap gap-1.5">
            {[0, 1, 2, 3, 4, 5, 6].map((d) => (
              <button
                key={d}
                type="button"
                onClick={() => toggleDay(d)}
                aria-pressed={days.includes(d)}
                className={cn(
                  'rounded-md border px-2 py-0.5 text-xs',
                  days.includes(d)
                    ? 'border-accent bg-accent text-accent-fg'
                    : 'border-line text-fg-subtle hover:bg-surface-3',
                )}
              >
                {t(`maintenance.days.${d}`)}
              </button>
            ))}
          </div>
          {error ? <p className="mt-2 text-sm text-danger">{error}</p> : null}
        </div>
      </CardBody>
    </Card>
  )
}
