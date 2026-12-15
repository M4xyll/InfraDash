import { Bot, MapPin } from 'lucide-react'
import { useId, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import type { IPAddress, IPStatus } from '@/api/types'
import { Form, FormError, useZodForm } from '@/components/forms'
import { Button } from '@/components/ui/Button'
import { Dialog, DialogContent } from '@/components/ui/Dialog'
import { Sheet, SheetContent } from '@/components/ui/Sheet'
import { notify } from '@/components/ui/toast'

import { useCreateAddress, useUpdateAddress } from '../api'
import { useOpenSession } from '../hooks/useOpenSession'
import {
  addressDefaults,
  addressSchema,
  toCreateAddressRequest,
  toUpdateAddressRequest,
  type AddressFormValues,
} from '../lib/addressSchema'
import { AddressFields } from './AddressFields'

/** What the editor works on: an existing address, or a new one (optionally prefilled). */
export type AddressEditorTarget =
  | { mode: 'edit'; ip: IPAddress }
  | { mode: 'create'; address?: string; status?: IPStatus; lockAddress?: boolean }

export interface AddressEditorProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  target: AddressEditorTarget
  /** 'sheet' on list pages, 'dialog' for quick edits from the grid. */
  variant?: 'sheet' | 'dialog'
}

/** Create or edit an IP address record. */
export function AddressEditor({
  open,
  onOpenChange,
  target,
  variant = 'sheet',
}: AddressEditorProps) {
  const session = useOpenSession(open)
  const content = (
    <AddressEditorContent
      key={session}
      target={target}
      variant={variant}
      onDone={() => onOpenChange(false)}
    />
  )
  return variant === 'sheet' ? (
    <Sheet open={open} onOpenChange={onOpenChange}>
      {content}
    </Sheet>
  ) : (
    <Dialog open={open} onOpenChange={onOpenChange}>
      {content}
    </Dialog>
  )
}

function AddressEditorContent({
  target,
  variant,
  onDone,
}: {
  target: AddressEditorTarget
  variant: 'sheet' | 'dialog'
  onDone: () => void
}) {
  const { t } = useTranslation('ipam')
  const formId = useId()
  const create = useCreateAddress()
  const update = useUpdateAddress()
  const ip = target.mode === 'edit' ? target.ip : null
  const form = useZodForm(addressSchema, {
    defaultValues:
      target.mode === 'edit'
        ? addressDefaults(target.ip)
        : addressDefaults(null, { address: target.address, status: target.status }),
  })
  const pending = create.isPending || update.isPending
  const locked = target.mode === 'edit' || Boolean(target.lockAddress)

  const submit = async (values: AddressFormValues) => {
    if (ip) {
      const saved = await update.mutateAsync({
        id: ip.id,
        body: toUpdateAddressRequest(values, ip),
      })
      notify.success(t('address.updated', { address: saved.address }))
    } else {
      const saved = await create.mutateAsync(toCreateAddressRequest(values))
      notify.success(t('address.created', { address: saved.address }))
    }
    onDone()
  }

  const title = ip
    ? t('address.editTitle', { address: ip.address })
    : target.mode === 'create' && target.lockAddress && target.address
      ? t('address.assignTitle', { address: target.address })
      : t('address.createTitle')
  const description = ip
    ? ip.subnet
      ? t('address.inSubnet', { cidr: ip.subnet.cidr })
      : t('address.noSubnet')
    : t('address.createDescription')

  const footer: ReactNode = (
    <>
      <Button variant="ghost" onClick={onDone} disabled={pending}>
        {t('common:actions.cancel')}
      </Button>
      <Button type="submit" form={formId} variant="primary" loading={pending}>
        {ip ? t('address.submitEdit') : t('address.submitCreate')}
      </Button>
    </>
  )

  const body = (
    <Form id={formId} form={form} onSubmit={submit}>
      {ip && ip.source !== 'manual' ? (
        <p className="flex items-start gap-2 rounded-md border border-accent-line bg-accent-soft px-3 py-2 text-xs text-fg-muted">
          <Bot aria-hidden className="mt-0.5 size-4 shrink-0 text-accent-ink" />
          {t('address.discoveredNotice', { source: t(`source.${ip.source}`) })}
        </p>
      ) : null}
      <FormError />
      <AddressFields
        control={form.control}
        addressLocked={locked}
        selectedAsset={ip?.asset ?? null}
      />
    </Form>
  )

  return variant === 'sheet' ? (
    <SheetContent
      size="md"
      icon={<MapPin />}
      title={title}
      description={description}
      footer={footer}
    >
      {body}
    </SheetContent>
  ) : (
    <DialogContent
      size="lg"
      icon={<MapPin />}
      title={title}
      description={description}
      footer={footer}
    >
      {body}
    </DialogContent>
  )
}
