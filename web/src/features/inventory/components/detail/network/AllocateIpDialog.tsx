import { Network } from 'lucide-react'
import { useWatch } from 'react-hook-form'
import { useTranslation } from 'react-i18next'

import type { Asset } from '@/api/types'
import { Form } from '@/components/forms/Form'
import { FormError } from '@/components/forms/FormError'
import { FormRadioGroupField } from '@/components/forms/FormRadioGroupField'
import { FormSwitchField } from '@/components/forms/FormSwitchField'
import { FormTextField } from '@/components/forms/FormTextField'
import { SubmitButton } from '@/components/forms/SubmitButton'
import { useZodForm } from '@/components/forms/useZodForm'
import { Button } from '@/components/ui/Button'
import { DialogContent, DialogFooter } from '@/components/ui/Dialog'
import { notify } from '@/components/ui/toast'

import {
  allocateSchema,
  emptyAllocation,
  toAllocateRequest,
  type AllocateInput,
  type AllocateValues,
} from '../../../lib/allocateSchema'
import { useAllocateAddress } from '../../../relatedApi'

import { SubnetField } from './SubnetField'

/**
 * Picks a subnet and takes its next free address for the asset. Rendered
 * inside a <Dialog>; the content remounts at each opening.
 */
export function AllocateIpDialog({
  asset,
  onDone,
}: {
  asset: Pick<Asset, 'id' | 'name' | 'primary_ip'>
  onDone: () => void
}) {
  const { t } = useTranslation('inventory')
  const allocate = useAllocateAddress(asset.id)
  const form = useZodForm(allocateSchema, {
    defaultValues: emptyAllocation(asset.primary_ip !== null),
  })
  const status = useWatch({ control: form.control, name: 'status' })

  const submit = async (values: AllocateValues) => {
    if (!values.subnet_id) return
    const ip = await allocate.mutateAsync({
      subnetId: values.subnet_id,
      body: toAllocateRequest(asset.id, values),
    })
    notify.success(t('network.allocated', { address: ip.address, name: asset.name }))
    onDone()
  }

  return (
    <DialogContent
      size="md"
      icon={<Network />}
      title={t('network.allocateTitle')}
      description={t('network.allocateDescription', { name: asset.name })}
    >
      <Form form={form} onSubmit={submit}>
        <FormError />
        <SubnetField />
        <FormRadioGroupField<AllocateInput, 'assigned' | 'reserved'>
          name="status"
          label={t('network.status')}
          orientation="horizontal"
          options={[
            { value: 'assigned', label: t('common:status.ip.assigned') },
            { value: 'reserved', label: t('common:status.ip.reserved') },
          ]}
        />
        <FormTextField<AllocateInput>
          name="dns_name"
          label={t('network.dnsName')}
          mono
          autoComplete="off"
          spellCheck={false}
          placeholder={t('network.dnsPlaceholder')}
        />
        <FormTextField<AllocateInput>
          name="description"
          label={t('network.addressDescription')}
          autoComplete="off"
        />
        {status === 'assigned' ? (
          <FormSwitchField<AllocateInput>
            name="is_primary"
            label={t('network.primary')}
            description={t('network.primaryHint')}
          />
        ) : null}
        <DialogFooter className="-mx-5 mt-1 -mb-5">
          <Button variant="ghost" onClick={onDone}>
            {t('common:actions.cancel')}
          </Button>
          <SubmitButton>{t('network.allocate')}</SubmitButton>
        </DialogFooter>
      </Form>
    </DialogContent>
  )
}
