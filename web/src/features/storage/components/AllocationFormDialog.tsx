import { Layers } from 'lucide-react'
import { useId } from 'react'
import { useTranslation } from 'react-i18next'

import type { StorageAllocation, StoragePool } from '@/api/types'
import {
  Form,
  FormAssetPickerField,
  FormByteSizeField,
  FormError,
  FormTextareaField,
  FormTextField,
  useZodForm,
} from '@/components/forms'
import { Button } from '@/components/ui/Button'
import { Dialog, DialogContent } from '@/components/ui/Dialog'
import { notify } from '@/components/ui/toast'

import { useCreateAllocation, useUpdateAllocation } from '../api'
import { useOpenSession } from '../hooks/useOpenSession'
import {
  allocationDefaults,
  allocationSchema,
  toCreateAllocationRequest,
  toUpdateAllocationRequest,
  type AllocationFormValues,
} from '../lib/poolSchema'

export interface AllocationFormDialogProps {
  pool: StoragePool
  allocation: StorageAllocation | null
  open: boolean
  onOpenChange: (open: boolean) => void
}

/** Add or edit a manual allocation (a disk or share carved from the pool). */
export function AllocationFormDialog({
  pool,
  allocation,
  open,
  onOpenChange,
}: AllocationFormDialogProps) {
  const session = useOpenSession(open)
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <AllocationFormContent
        key={session}
        pool={pool}
        allocation={allocation}
        onDone={() => onOpenChange(false)}
      />
    </Dialog>
  )
}

function AllocationFormContent({
  pool,
  allocation,
  onDone,
}: {
  pool: StoragePool
  allocation: StorageAllocation | null
  onDone: () => void
}) {
  const { t } = useTranslation('storage')
  const formId = useId()
  const create = useCreateAllocation()
  const update = useUpdateAllocation()
  const form = useZodForm(allocationSchema, { defaultValues: allocationDefaults(allocation) })
  const pending = create.isPending || update.isPending

  const submit = async (values: AllocationFormValues) => {
    if (allocation) {
      await update.mutateAsync({ id: allocation.id, body: toUpdateAllocationRequest(values) })
      notify.success(t('allocations.updated'))
    } else {
      await create.mutateAsync(toCreateAllocationRequest(pool.id, values))
      notify.success(t('allocations.created'))
    }
    onDone()
  }

  return (
    <DialogContent
      size="lg"
      icon={<Layers />}
      title={allocation ? t('allocations.editTitle') : t('allocations.createTitle')}
      description={t('allocations.dialogDescription', { pool: pool.name })}
      footer={
        <>
          <Button variant="ghost" onClick={onDone} disabled={pending}>
            {t('common:actions.cancel')}
          </Button>
          <Button type="submit" form={formId} variant="primary" loading={pending}>
            {allocation ? t('allocations.submitEdit') : t('allocations.submitCreate')}
          </Button>
        </>
      }
    >
      <Form id={formId} form={form} onSubmit={submit}>
        <FormError />
        <FormAssetPickerField
          name="asset_id"
          label={t('allocations.asset')}
          description={t('allocations.assetHint')}
          selected={allocation?.asset ?? null}
        />
        <div className="grid gap-4 sm:grid-cols-2">
          <FormTextField
            name="name"
            label={t('allocations.name')}
            placeholder="vm-101-disk-0"
            autoComplete="off"
            mono
          />
          <FormByteSizeField
            name="size_bytes"
            label={t('allocations.size')}
            required
            units={['GiB', 'TiB']}
          />
        </div>
        <FormTextareaField name="notes" label={t('allocations.notes')} rows={2} />
      </Form>
    </DialogContent>
  )
}
