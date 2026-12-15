import { Lock, Network, Sparkles } from 'lucide-react'
import { useId } from 'react'
import { useWatch } from 'react-hook-form'
import { useTranslation } from 'react-i18next'

import type { Subnet } from '@/api/types'
import {
  Form,
  FormAssetPickerField,
  FormError,
  FormLocationPickerField,
  FormNumberField,
  FormSwitchField,
  FormTagsField,
  FormTextareaField,
  FormTextField,
  useZodForm,
} from '@/components/forms'
import { Button } from '@/components/ui/Button'
import { Sheet, SheetContent } from '@/components/ui/Sheet'
import { notify } from '@/components/ui/toast'

import { useCreateSubnet, useUpdateSubnet } from '../api'
import { useOpenSession } from '../hooks/useOpenSession'
import { parseCidr, suggestGateway } from '../lib/cidr'
import {
  MAX_DNS_SERVERS,
  subnetDefaults,
  subnetSchema,
  toCreateSubnetRequest,
  toUpdateSubnetRequest,
} from '../lib/subnetSchema'
import { CidrPreview } from './CidrPreview'
import { FormSection } from './FormSection'

export interface SubnetFormSheetProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  /** Subnet to edit; null/undefined creates one. */
  subnet?: Subnet | null
}

/** Create/edit a subnet, with a live CIDR calculator and gateway suggestion. */
export function SubnetFormSheet({ open, onOpenChange, subnet }: SubnetFormSheetProps) {
  const session = useOpenSession(open)
  return (
    <Sheet open={open} onOpenChange={onOpenChange}>
      <SubnetFormContent key={session} subnet={subnet ?? null} onDone={() => onOpenChange(false)} />
    </Sheet>
  )
}

function SubnetFormContent({ subnet, onDone }: { subnet: Subnet | null; onDone: () => void }) {
  const { t } = useTranslation('ipam')
  const formId = useId()
  const editing = subnet !== null
  const create = useCreateSubnet()
  const update = useUpdateSubnet()
  const form = useZodForm(subnetSchema, { defaultValues: subnetDefaults(subnet) })
  const [cidr, gateway] = useWatch({ control: form.control, name: ['cidr', 'gateway'] })
  const info = parseCidr(cidr)
  const suggestion = info && info.usable > 0n ? suggestGateway(info) : null
  const pending = create.isPending || update.isPending

  const submit = async (values: Parameters<typeof toCreateSubnetRequest>[0]) => {
    if (subnet) {
      const saved = await update.mutateAsync({ id: subnet.id, body: toUpdateSubnetRequest(values) })
      notify.success(t('form.updated', { cidr: saved.cidr }))
    } else {
      const saved = await create.mutateAsync(toCreateSubnetRequest(values))
      notify.success(t('form.created', { cidr: saved.cidr }))
    }
    onDone()
  }

  return (
    <SheetContent
      size="lg"
      icon={<Network />}
      title={editing ? t('form.editTitle', { cidr: subnet.cidr }) : t('form.createTitle')}
      description={editing ? t('form.editDescription') : t('form.createDescription')}
      footer={
        <>
          <Button variant="ghost" onClick={onDone} disabled={pending}>
            {t('common:actions.cancel')}
          </Button>
          <Button type="submit" form={formId} variant="primary" loading={pending}>
            {editing ? t('form.submitEdit') : t('form.submitCreate')}
          </Button>
        </>
      }
    >
      <Form id={formId} form={form} onSubmit={submit} className="gap-6">
        <FormError />
        <FormSection title={t('form.sections.network')}>
          <FormTextField
            name="cidr"
            label={t('form.cidr')}
            required={!editing}
            readOnly={editing}
            mono
            autoComplete="off"
            spellCheck={false}
            placeholder={t('form.cidrPlaceholder')}
            description={editing ? t('form.cidrLocked') : t('form.cidrHint')}
            suffix={editing ? <Lock aria-hidden /> : undefined}
          />
          {!editing ? <CidrPreview value={cidr} /> : null}
          <FormTextField
            name="name"
            label={t('form.name')}
            placeholder={t('form.namePlaceholder')}
            autoComplete="off"
          />
          <FormTextareaField name="description" label={t('form.description')} rows={2} />
        </FormSection>

        <FormSection title={t('form.sections.routing')}>
          <div className="grid gap-4 sm:grid-cols-[minmax(0,1fr)_9rem]">
            <div className="flex flex-col gap-1.5">
              <FormTextField
                name="gateway"
                label={t('form.gateway')}
                mono
                autoComplete="off"
                spellCheck={false}
                placeholder={suggestion ?? ''}
              />
              {suggestion && gateway === '' ? (
                <Button
                  size="xs"
                  variant="ghost"
                  icon={<Sparkles />}
                  className="self-start"
                  onClick={() =>
                    form.setValue('gateway', suggestion, {
                      shouldDirty: true,
                      shouldValidate: true,
                    })
                  }
                >
                  {t('form.useGateway', { ip: suggestion })}
                </Button>
              ) : null}
            </div>
            <FormNumberField
              name="vlan_id"
              label={t('form.vlan')}
              min={1}
              max={4094}
              placeholder="1–4094"
            />
          </div>
          <FormTagsField
            name="dns_servers"
            label={t('form.dns')}
            placeholder={t('form.dnsPlaceholder')}
            description={t('form.dnsHint')}
            maxTags={MAX_DNS_SERVERS}
          />
          <FormSwitchField
            name="is_public"
            label={t('form.public')}
            description={t('form.publicHint')}
          />
        </FormSection>

        <FormSection title={t('form.sections.placement')}>
          <div className="grid gap-4 sm:grid-cols-2">
            <FormLocationPickerField
              name="location_id"
              label={t('form.location')}
              selected={subnet?.location ?? null}
            />
            <FormAssetPickerField
              name="routed_to_asset_id"
              label={t('form.routedTo')}
              selected={subnet?.routed_to ?? null}
            />
          </div>
          <p className="-mt-2 text-xs text-fg-subtle">{t('form.routedToHint')}</p>
          <FormTagsField name="tags" label={t('form.tags')} />
        </FormSection>
      </Form>
    </SheetContent>
  )
}
