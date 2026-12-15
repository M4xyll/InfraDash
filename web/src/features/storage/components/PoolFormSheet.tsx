import { createElement, useId } from 'react'
import { useTranslation } from 'react-i18next'
import { Bot, Database } from 'lucide-react'

import type { StoragePool } from '@/api/types'
import {
  Form,
  FormAssetPickerField,
  FormByteSizeField,
  FormError,
  FormLocationPickerField,
  FormSelectField,
  FormSwitchField,
  FormTagsField,
  FormTextareaField,
  FormTextField,
  useZodForm,
} from '@/components/forms'
import type { ByteUnit } from '@/components/forms/byteUnits'
import { Button } from '@/components/ui/Button'
import { Sheet, SheetContent } from '@/components/ui/Sheet'
import { notify } from '@/components/ui/toast'

import { useCreatePool, useUpdatePool } from '../api'
import { useOpenSession } from '../hooks/useOpenSession'
import { POOL_TYPE_ICONS, POOL_TYPES, isDiscovered } from '../lib/poolTypes'
import {
  poolDefaults,
  poolSchema,
  toCreatePoolRequest,
  toUpdatePoolRequest,
  type PoolFormValues,
} from '../lib/poolSchema'
import { FormSection } from './FormSection'

const UNITS: readonly ByteUnit[] = ['GiB', 'TiB', 'PiB']

export interface PoolFormSheetProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  pool?: StoragePool | null
}

/** Create/edit a storage pool. Discovered pools only expose location and notes. */
export function PoolFormSheet({ open, onOpenChange, pool }: PoolFormSheetProps) {
  const session = useOpenSession(open)
  return (
    <Sheet open={open} onOpenChange={onOpenChange}>
      <PoolFormContent key={session} pool={pool ?? null} onDone={() => onOpenChange(false)} />
    </Sheet>
  )
}

function PoolFormContent({ pool, onDone }: { pool: StoragePool | null; onDone: () => void }) {
  const { t } = useTranslation('storage')
  const formId = useId()
  const create = useCreatePool()
  const update = useUpdatePool()
  const form = useZodForm(poolSchema, { defaultValues: poolDefaults(pool) })
  const pending = create.isPending || update.isPending
  const locked = pool !== null && isDiscovered(pool)

  const submit = async (values: PoolFormValues) => {
    if (pool) {
      const saved = await update.mutateAsync({
        id: pool.id,
        body: toUpdatePoolRequest(values, pool),
      })
      notify.success(t('form.updated', { name: saved.name }))
    } else {
      const saved = await create.mutateAsync(toCreatePoolRequest(values))
      notify.success(t('form.created', { name: saved.name }))
    }
    onDone()
  }

  const typeOptions = POOL_TYPES.map((type) => ({
    value: type,
    label: t(`types.${type}`),
    icon: createElement(POOL_TYPE_ICONS[type], { 'aria-hidden': true }),
  }))

  return (
    <SheetContent
      size="lg"
      icon={<Database />}
      title={pool ? t('form.editTitle', { name: pool.name }) : t('form.createTitle')}
      description={pool ? undefined : t('form.createDescription')}
      footer={
        <>
          <Button variant="ghost" onClick={onDone} disabled={pending}>
            {t('common:actions.cancel')}
          </Button>
          <Button type="submit" form={formId} variant="primary" loading={pending}>
            {pool ? t('form.submitEdit') : t('form.submitCreate')}
          </Button>
        </>
      }
    >
      <Form id={formId} form={form} onSubmit={submit} className="gap-6">
        {locked ? (
          <p className="flex items-start gap-2 rounded-md border border-accent-line bg-accent-soft px-3 py-2.5 text-sm text-fg-muted">
            <Bot aria-hidden className="mt-0.5 size-4 shrink-0 text-accent-ink" />
            <span>{t('form.discovered', { source: t(`source.${pool.source}`) })}</span>
          </p>
        ) : null}
        <FormError />
        <FormSection title={t('form.sections.pool')}>
          <div className="grid gap-4 sm:grid-cols-2">
            <FormTextField
              name="name"
              label={t('form.name')}
              required
              disabled={locked}
              autoComplete="off"
              placeholder="local-zfs"
            />
            <FormSelectField
              name="type"
              label={t('form.type')}
              options={typeOptions}
              required
              disabled={locked}
            />
          </div>
          <FormSwitchField
            name="enabled"
            label={t('form.enabled')}
            description={t('form.enabledHint')}
            disabled={locked}
          />
        </FormSection>
        <FormSection title={t('form.sections.capacity')}>
          <div className="grid gap-4 sm:grid-cols-2">
            <FormByteSizeField
              name="total_bytes"
              label={t('form.total')}
              required
              units={UNITS}
              disabled={locked}
            />
            <FormByteSizeField
              name="used_bytes"
              label={t('form.used')}
              units={UNITS}
              disabled={locked}
            />
          </div>
          <FormSwitchField
            name="shared"
            label={t('form.shared')}
            description={t('form.sharedHint')}
            disabled={locked}
          />
          <FormTagsField
            name="content"
            label={t('form.content')}
            description={t('form.contentHint')}
            placeholder="images, rootdir, backup"
            suggestions={['images', 'rootdir', 'backup', 'iso', 'vztmpl', 'snippets']}
            disabled={locked}
          />
        </FormSection>
        <FormSection title={t('form.sections.placement')}>
          <div className="grid gap-4 sm:grid-cols-2">
            <FormAssetPickerField
              name="asset_id"
              label={t('form.host')}
              description={t('form.hostHint')}
              selected={pool?.asset ?? null}
              disabled={locked}
            />
            <FormLocationPickerField
              name="location_id"
              label={t('form.location')}
              selected={pool?.location ?? null}
            />
          </div>
          <FormTextareaField name="notes" label={t('form.notes')} rows={3} />
        </FormSection>
      </Form>
    </SheetContent>
  )
}
