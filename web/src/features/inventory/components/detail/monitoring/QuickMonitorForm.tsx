import { Plus } from 'lucide-react'
import { useWatch } from 'react-hook-form'
import { useTranslation } from 'react-i18next'

import type { Asset } from '@/api/types'
import { Form } from '@/components/forms/Form'
import { FormError } from '@/components/forms/FormError'
import { FormNumberField } from '@/components/forms/FormNumberField'
import { FormTextField } from '@/components/forms/FormTextField'
import { SubmitButton } from '@/components/forms/SubmitButton'
import { useZodForm } from '@/components/forms/useZodForm'
import { Card, CardBody, CardHeader } from '@/components/ui/Card'
import { notify } from '@/components/ui/toast'
import { cn } from '@/lib/cn'

import {
  defaultQuickMonitor,
  quickMonitorSchema,
  toMonitorRequest,
  type QuickMonitorInput,
  type QuickMonitorValues,
} from '../../../lib/monitorForm'
import { useCreateMonitor } from '../../../relatedApi'

import { IntervalField } from './IntervalField'
import { MonitorTypeField } from './MonitorTypeField'

/** One-step monitor creation with defaults (ICMP on the primary IP, every minute). */
export function QuickMonitorForm({
  asset,
}: {
  asset: Pick<Asset, 'id' | 'name' | 'primary_ip' | 'hostname'>
}) {
  const { t } = useTranslation('inventory')
  const create = useCreateMonitor()
  const defaults = () =>
    defaultQuickMonitor(asset, t('monitoring.defaultName', { name: asset.name }))
  const form = useZodForm(quickMonitorSchema, { defaultValues: defaults() })
  const type = useWatch({ control: form.control, name: 'type' })

  const submit = async (values: QuickMonitorValues) => {
    const monitor = await create.mutateAsync(toMonitorRequest(asset.id, values))
    notify.success(t('monitoring.created', { name: monitor.name }))
    form.reset(defaults())
  }

  return (
    <Card>
      <CardHeader
        icon={<Plus />}
        title={t('monitoring.quickTitle')}
        description={t('monitoring.quickDescription')}
      />
      <CardBody>
        <Form form={form} onSubmit={submit} className="gap-3">
          <FormError />
          <FormTextField<QuickMonitorInput>
            name="name"
            label={t('monitoring.name')}
            required
            autoComplete="off"
          />
          <div className="grid grid-cols-2 gap-3">
            <MonitorTypeField asset={asset} />
            <IntervalField />
          </div>
          <div
            className={cn('grid gap-3', type === 'tcp' ? 'grid-cols-[1fr_6.5rem]' : 'grid-cols-1')}
          >
            <FormTextField<QuickMonitorInput>
              name="target"
              label={type === 'http' ? t('monitoring.url') : t('monitoring.target')}
              required
              mono
              autoComplete="off"
              spellCheck={false}
            />
            {type === 'tcp' ? (
              <FormNumberField<QuickMonitorInput>
                name="port"
                label={t('monitoring.port')}
                required
                min={1}
                max={65535}
              />
            ) : null}
          </div>
          <SubmitButton className="self-end" icon={<Plus />}>
            {t('monitoring.add')}
          </SubmitButton>
        </Form>
      </CardBody>
    </Card>
  )
}
