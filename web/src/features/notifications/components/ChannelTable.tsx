import { BellRing, CircleAlert, Ellipsis, Eye, Pencil, Plus, Send, Trash2 } from 'lucide-react'
import { useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import type { NotificationChannel } from '@/api/types'
import { DataTable, type DataTableColumn } from '@/components/data/DataTable'
import { TimeAgo } from '@/components/data/TimeAgo'
import { Button } from '@/components/ui/Button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/DropdownMenu'
import { EmptyState } from '@/components/ui/EmptyState'
import { IconButton } from '@/components/ui/IconButton'
import { Switch } from '@/components/ui/Switch'

import { ChannelTypeIcon } from './ChannelTypeIcon'
import { EventsCell } from './EventsCell'
import { LastErrorCell } from './LastErrorCell'

export interface ChannelTableProps {
  channels: readonly NotificationChannel[] | undefined
  loading: boolean
  error: unknown
  onRetry: () => void
  canWrite: boolean
  /** Ids of channels whose test send is running. */
  testing: ReadonlySet<string>
  onOpen: (channel: NotificationChannel) => void
  onCreate: () => void
  onToggle: (channel: NotificationChannel, enabled: boolean) => void
  onTest: (channel: NotificationChannel) => void
  onDelete: (channel: NotificationChannel) => void
}

/** Notification channels: type, subscriptions, delivery state and actions. */
export function ChannelTable({
  channels,
  loading,
  error,
  onRetry,
  canWrite,
  testing,
  onOpen,
  onCreate,
  onToggle,
  onTest,
  onDelete,
}: ChannelTableProps) {
  const { t } = useTranslation('notifications')

  const columns = useMemo<DataTableColumn<NotificationChannel>[]>(
    () => [
      {
        id: 'name',
        header: t('table.name'),
        sortValue: (c) => c.name.toLowerCase(),
        cell: (c) => (
          <div className="flex min-w-0 items-center gap-2.5">
            <ChannelTypeIcon type={c.type} size="sm" />
            <div className="flex min-w-0 flex-col">
              <button
                type="button"
                onClick={() => onOpen(c)}
                className="truncate rounded-xs text-left font-medium text-fg underline-offset-2 hover:text-accent-ink hover:underline"
              >
                {c.name}
              </button>
              <span className="truncate text-xs text-fg-subtle md:hidden">
                {t(`types.${c.type}.name`)}
              </span>
              {c.last_error ? (
                // The last-error column is hidden on small screens: keep a visible hint.
                <span className="flex items-center gap-1 text-xs text-down lg:hidden">
                  <CircleAlert className="size-3 shrink-0" aria-hidden />
                  {t('table.deliveryFailing')}
                </span>
              ) : null}
            </div>
          </div>
        ),
      },
      {
        id: 'type',
        header: t('table.type'),
        hideBelow: 'md',
        sortValue: (c) => c.type,
        cell: (c) => <span className="text-fg-muted">{t(`types.${c.type}.name`)}</span>,
      },
      {
        id: 'events',
        header: t('table.events'),
        sortValue: (c) => c.events.length,
        cell: (c) => <EventsCell channel={c} onOpen={onOpen} />,
      },
      {
        id: 'enabled',
        header: t('table.enabled'),
        sortValue: (c) => (c.enabled ? 1 : 0),
        cell: (c) => (
          <Switch
            size="sm"
            checked={c.enabled}
            disabled={!canWrite}
            onCheckedChange={(checked) => onToggle(c, checked)}
            aria-label={t('table.enableLabel', { name: c.name })}
          />
        ),
      },
      {
        id: 'last_sent',
        header: t('table.lastSent'),
        hideBelow: 'sm',
        sortValue: (c) => c.last_sent_at ?? '',
        cell: (c) => (
          <TimeAgo date={c.last_sent_at} fallback={t('table.never')} className="text-fg-muted" />
        ),
      },
      {
        id: 'last_error',
        header: t('table.lastError'),
        hideBelow: 'lg',
        cell: (c) => <LastErrorCell channel={c} onOpen={onOpen} />,
      },
      {
        id: 'actions',
        header: <span className="sr-only">{t('table.actions')}</span>,
        align: 'right',
        width: '3rem',
        cell: (c) => (
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <IconButton
                size="sm"
                icon={<Ellipsis />}
                label={t('table.actionsFor', { name: c.name })}
                tooltip={false}
                loading={testing.has(c.id)}
              />
            </DropdownMenuTrigger>
            <DropdownMenuContent>
              <DropdownMenuItem icon={canWrite ? <Pencil /> : <Eye />} onSelect={() => onOpen(c)}>
                {canWrite ? t('common:actions.edit') : t('actions.view')}
              </DropdownMenuItem>
              {canWrite ? (
                <>
                  <DropdownMenuItem icon={<Send />} onSelect={() => onTest(c)}>
                    {t('actions.sendTest')}
                  </DropdownMenuItem>
                  <DropdownMenuSeparator />
                  <DropdownMenuItem tone="danger" icon={<Trash2 />} onSelect={() => onDelete(c)}>
                    {t('common:actions.delete')}
                  </DropdownMenuItem>
                </>
              ) : null}
            </DropdownMenuContent>
          </DropdownMenu>
        ),
      },
    ],
    [t, canWrite, testing, onOpen, onToggle, onTest, onDelete],
  )

  return (
    <DataTable
      caption={t('table.caption')}
      columns={columns}
      rows={channels}
      getRowId={(c) => c.id}
      loading={loading}
      error={error}
      onRetry={onRetry}
      clientSort
      defaultClientSort="name"
      skeletonRows={4}
      empty={
        <EmptyState
          size="compact"
          icon={<BellRing />}
          title={t('empty.title')}
          description={t('empty.description')}
          action={
            canWrite ? (
              <Button icon={<Plus />} onClick={onCreate}>
                {t('actions.add')}
              </Button>
            ) : null
          }
        />
      }
    />
  )
}
