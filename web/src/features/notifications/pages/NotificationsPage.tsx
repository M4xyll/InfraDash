import { Plus } from 'lucide-react'
import { useCallback, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import type { NotificationChannel } from '@/api/types'
import { Button } from '@/components/ui/Button'
import { ConfirmDialog } from '@/components/ui/ConfirmDialog'
import { PageHeader } from '@/components/ui/PageHeader'
import { Sheet } from '@/components/ui/Sheet'
import { notify } from '@/components/ui/toast'
import { useCreateParam } from '@/features/integrations/hooks/useCreateParam'
import { usePermission } from '@/lib/hooks/usePermission'
import { PERMISSIONS } from '@/lib/permissions'

import { useChannels, useDeleteChannel, useTestChannel, useToggleChannel } from '../api'
import { ChannelSheetBody } from '../components/ChannelSheet'
import { ChannelTable } from '../components/ChannelTable'

/** `/notifications`: channels that receive alerts (webhook, Discord, Slack, Telegram). */
export function NotificationsPage() {
  const { t } = useTranslation('notifications')
  const canWrite = usePermission(PERMISSIONS.monitoringWrite)
  const channels = useChannels()
  const { mutate: toggle } = useToggleChannel()
  const remove = useDeleteChannel()
  const { mutate: sendTest } = useTestChannel()
  const [createOpen, setCreateOpen] = useCreateParam()
  const [editingId, setEditingId] = useState<string | null>(null)
  const [deleting, setDeleting] = useState<NotificationChannel | null>(null)
  const [testing, setTesting] = useState<ReadonlySet<string>>(() => new Set())

  const target = createOpen && canWrite ? 'new' : editingId
  // Keep the last content mounted while the sheet animates out.
  const [shown, setShown] = useState(target)
  if (target !== null && target !== shown) setShown(target)
  const shownChannel =
    shown && shown !== 'new' ? (channels.data?.find((c) => c.id === shown) ?? null) : null
  const sheetOpen = target !== null && (target === 'new' || shownChannel !== null)
  // Every opening starts from a fresh form (also when reopened from the URL).
  const [session, setSession] = useState({ open: sheetOpen, count: 0 })
  if (session.open !== sheetOpen)
    setSession({ open: sheetOpen, count: sheetOpen ? session.count + 1 : session.count })

  const openCreate = useCallback(() => {
    setEditingId(null)
    setCreateOpen(true)
  }, [setCreateOpen])
  const openChannel = useCallback((channel: NotificationChannel) => setEditingId(channel.id), [])
  const closeSheet = () => {
    setCreateOpen(false)
    setEditingId(null)
  }

  const onToggle = useCallback(
    (channel: NotificationChannel, enabled: boolean) =>
      toggle(
        { id: channel.id, enabled },
        {
          onSuccess: () =>
            notify.success(t(enabled ? 'toast.enabled' : 'toast.disabled', { name: channel.name })),
        },
      ),
    [toggle, t],
  )

  const onTest = useCallback(
    (channel: NotificationChannel) => {
      setTesting((s) => new Set(s).add(channel.id))
      sendTest(channel.id, {
        onSuccess: (result) => {
          if (result.ok)
            notify.success(t('toast.testSent', { name: channel.name }), result.message || undefined)
          else
            toast.error(t('toast.testFailed', { name: channel.name }), {
              description: result.message || undefined,
            })
        },
        onError: (error) => notify.error(error, t('toast.testFailed', { name: channel.name })),
        onSettled: () =>
          setTesting((s) => {
            const next = new Set(s)
            next.delete(channel.id)
            return next
          }),
      })
    },
    [sendTest, t],
  )

  return (
    <>
      <PageHeader
        title={t('notifications.title')}
        description={t('notifications.description')}
        actions={
          canWrite ? (
            <Button variant="primary" icon={<Plus />} onClick={openCreate}>
              {t('actions.add')}
            </Button>
          ) : null
        }
      />

      <ChannelTable
        channels={channels.data}
        loading={channels.isPending}
        error={channels.error}
        onRetry={() => void channels.refetch()}
        canWrite={canWrite}
        testing={testing}
        onOpen={openChannel}
        onCreate={openCreate}
        onToggle={onToggle}
        onTest={onTest}
        onDelete={setDeleting}
      />

      <Sheet open={sheetOpen} onOpenChange={(open) => !open && closeSheet()}>
        {shown === 'new' || shownChannel ? (
          <ChannelSheetBody
            key={`${session.count}:${shown ?? 'none'}`}
            channel={shownChannel}
            canWrite={canWrite}
            onDone={closeSheet}
          />
        ) : null}
      </Sheet>

      <ConfirmDialog
        open={deleting !== null}
        onOpenChange={(open) => !open && setDeleting(null)}
        title={t('delete.title', { name: deleting?.name ?? '' })}
        description={t('delete.description')}
        confirmLabel={t('delete.confirm')}
        onConfirm={async () => {
          if (!deleting) return
          await remove.mutateAsync(deleting.id)
          notify.success(t('toast.deleted', { name: deleting.name }))
        }}
      />
    </>
  )
}
