import { useId, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'

import type { NotificationChannel, NotificationType } from '@/api/types'
import { Button } from '@/components/ui/Button'
import { SheetClose, SheetContent } from '@/components/ui/Sheet'
import { notify } from '@/components/ui/toast'

import { useCreateChannel, useUpdateChannel } from '../api'
import {
  buildCreateChannelRequest,
  buildUpdateChannelRequest,
  type ChannelCarry,
  type ChannelFormValues,
} from '../lib/channelForm'

import { ChannelForm, type ChannelFormHandle } from './ChannelForm'
import { ChannelTestPanel } from './ChannelTestPanel'
import { ChannelTypeIcon } from './ChannelTypeIcon'
import { ChannelTypePicker } from './ChannelTypePicker'

export interface ChannelSheetBodyProps {
  /** Channel being edited, or null to create one. */
  channel: NotificationChannel | null
  canWrite: boolean
  onDone: () => void
}

/** Create/edit panel of a notification channel. */
export function ChannelSheetBody({ channel, canWrite, onDone }: ChannelSheetBodyProps) {
  const { t } = useTranslation('notifications')
  const formId = useId()
  const formRef = useRef<ChannelFormHandle>(null)
  const [type, setType] = useState<NotificationType>(channel?.type ?? 'discord')
  const [carry, setCarry] = useState<ChannelCarry | undefined>(undefined)
  const create = useCreateChannel()
  const update = useUpdateChannel()
  const pending = create.isPending || update.isPending
  const readOnly = !canWrite

  const switchType = (next: NotificationType) => {
    if (next === type) return
    setCarry(formRef.current?.carry())
    setType(next)
  }

  const submit = async (values: ChannelFormValues) => {
    if (channel) {
      await update.mutateAsync({ id: channel.id, body: buildUpdateChannelRequest(channel, values) })
      notify.success(t('toast.updated', { name: values.name.trim() }))
    } else {
      const created = await create.mutateAsync(buildCreateChannelRequest(type, values))
      notify.success(t('toast.created', { name: created.name }), t('toast.createdHint'))
    }
    onDone()
  }

  return (
    <SheetContent
      size="lg"
      icon={<ChannelTypeIcon type={type} size="sm" className="border-0 bg-transparent" />}
      title={channel ? channel.name : t('sheet.createTitle')}
      description={channel ? t(`types.${channel.type}.name`) : t('sheet.createDescription')}
      footer={
        <>
          <SheetClose asChild>
            <Button variant="ghost">
              {readOnly ? t('common:actions.close') : t('common:actions.cancel')}
            </Button>
          </SheetClose>
          {canWrite ? (
            <Button type="submit" form={formId} variant="primary" loading={pending}>
              {channel ? t('common:actions.save') : t('sheet.create')}
            </Button>
          ) : null}
        </>
      }
    >
      <div className="flex flex-col gap-5">
        {!channel && canWrite ? <ChannelTypePicker value={type} onChange={switchType} /> : null}
        <ChannelForm
          key={type}
          ref={formRef}
          id={formId}
          type={type}
          channel={channel}
          carry={carry}
          disabled={readOnly}
          onSubmit={submit}
        />
        {type === 'webhook' ? (
          <p className="rounded-md border border-line-subtle bg-surface-2/40 px-3 py-2.5 text-xs text-fg-subtle">
            {t('sheet.webhookFormat')}
          </p>
        ) : null}
        {channel ? <ChannelTestPanel channel={channel} canWrite={canWrite} /> : null}
      </div>
    </SheetContent>
  )
}
