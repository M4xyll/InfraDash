import { WandSparkles } from 'lucide-react'
import { useId } from 'react'
import { useWatch } from 'react-hook-form'
import { useTranslation } from 'react-i18next'

import type { IPAddress, Subnet } from '@/api/types'
import { hasStatus } from '@/api/errors'
import {
  Form,
  FormAssetPickerField,
  FormError,
  FormRadioGroupField,
  FormSwitchField,
  FormTextareaField,
  FormTextField,
  useZodForm,
} from '@/components/forms'
import { Button } from '@/components/ui/Button'
import { Dialog, DialogContent } from '@/components/ui/Dialog'
import { notify } from '@/components/ui/toast'

import { useAllocateAddress } from '../api'
import { useOpenSession } from '../hooks/useOpenSession'
import {
  ALLOCATE_DEFAULTS,
  allocateSchema,
  toAllocateRequest,
  type AllocateFormValues,
} from '../lib/addressSchema'

export interface AllocateDialogProps {
  subnet: Subnet
  open: boolean
  onOpenChange: (open: boolean) => void
  /** Called with the address the server picked (e.g. to reveal it on the grid). */
  onAllocated?: (ip: IPAddress) => void
}

/** "Allocate next free": the server picks the first free address atomically. */
export function AllocateDialog({ subnet, open, onOpenChange, onAllocated }: AllocateDialogProps) {
  const session = useOpenSession(open)
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <AllocateContent
        key={session}
        subnet={subnet}
        onDone={(ip) => {
          onOpenChange(false)
          if (ip) onAllocated?.(ip)
        }}
      />
    </Dialog>
  )
}

function AllocateContent({
  subnet,
  onDone,
}: {
  subnet: Subnet
  onDone: (ip: IPAddress | null) => void
}) {
  const { t } = useTranslation('ipam')
  const formId = useId()
  const allocate = useAllocateAddress(subnet.id)
  const form = useZodForm(allocateSchema, { defaultValues: ALLOCATE_DEFAULTS })
  const status = useWatch({ control: form.control, name: 'status' })

  const submit = async (values: AllocateFormValues) => {
    try {
      const ip = await allocate.mutateAsync(toAllocateRequest(values))
      notify.success(t('allocate.done', { address: ip.address }))
      onDone(ip)
    } catch (error) {
      // 409 = no free address left: say so plainly instead of "conflict".
      if (!hasStatus(error, 409)) throw error
      form.setError('root.server', { type: 'server', message: t('allocate.full') })
    }
  }

  return (
    <DialogContent
      size="lg"
      icon={<WandSparkles />}
      title={t('allocate.title')}
      description={t('allocate.description', { cidr: subnet.cidr })}
      footer={
        <>
          <Button variant="ghost" onClick={() => onDone(null)} disabled={allocate.isPending}>
            {t('common:actions.cancel')}
          </Button>
          <Button type="submit" form={formId} variant="primary" loading={allocate.isPending}>
            {t('allocate.submit')}
          </Button>
        </>
      }
    >
      <Form id={formId} form={form} onSubmit={submit}>
        <FormError />
        <FormRadioGroupField
          name="status"
          label={t('address.status')}
          variant="cards"
          orientation="horizontal"
          options={[
            {
              value: 'assigned',
              label: t('common:status.ip.assigned'),
              description: t('address.statusHint.assigned'),
            },
            {
              value: 'reserved',
              label: t('common:status.ip.reserved'),
              description: t('address.statusHint.reserved'),
            },
          ]}
        />
        <FormAssetPickerField
          name="asset_id"
          label={t('address.asset')}
          required={status === 'assigned'}
          description={status === 'assigned' ? undefined : t('address.assetOptional')}
        />
        <FormTextField
          name="dns_name"
          label={t('address.dnsName')}
          mono
          autoComplete="off"
          spellCheck={false}
          placeholder="web-01.example.net"
        />
        <FormSwitchField
          name="is_primary"
          label={t('address.primary')}
          description={t('address.primaryHint')}
        />
        <FormTextareaField name="description" label={t('address.description')} rows={2} />
      </Form>
    </DialogContent>
  )
}
