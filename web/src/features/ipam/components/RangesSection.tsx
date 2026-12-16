import { Plus, Trash2 } from 'lucide-react'
import { useId, useState } from 'react'
import { useTranslation } from 'react-i18next'

import type { Subnet, SubnetRange } from '@/api/types'
import { Form, FormError, FormTextField, useZodForm } from '@/components/forms'
import { applyApiErrorToForm } from '@/components/forms'
import { Button } from '@/components/ui/Button'
import { ConfirmDialog } from '@/components/ui/ConfirmDialog'
import { IconButton } from '@/components/ui/IconButton'
import { SectionHeader } from '@/components/ui/SectionHeader'
import { notify } from '@/components/ui/toast'
import { BigCount } from '@/features/ipam/components/BigCount'

import { useCreateSubnetRange, useDeleteSubnetRange } from '../api'
import { rangeSchema, toCreateRangeRequest, type RangeFormInput } from '../lib/rangeSchema'

export interface RangesSectionProps {
  subnet: Subnet
  canWrite: boolean
}

/**
 * Owned ranges of a subnet: when it has some, only these addresses are ours
 * to hand out and the rest of the block is shown as "not ours". A range can
 * only be removed, never edited (delete and re-create).
 */
export function RangesSection({ subnet, canWrite }: RangesSectionProps) {
  const { t } = useTranslation('ipam')
  const [toRemove, setToRemove] = useState<SubnetRange | null>(null)
  const showSection = canWrite || subnet.ranges.length > 0
  if (!showSection) return null

  return (
    <section className="flex flex-col gap-4 panel p-5" aria-label={t('ranges.section')}>
      <SectionHeader title={t('ranges.title')} description={t('ranges.description')} />
      {subnet.ranges.length > 0 ? (
        <ul className="flex flex-col divide-y divide-line-subtle">
          {subnet.ranges.map((range) => (
            <li key={range.id} className="flex items-center gap-3 py-2.5 first:pt-0 last:pb-0">
              <span className="min-w-0 flex-1 truncate font-mono text-sm">
                {range.first} – {range.last}
              </span>
              <span className="numeric text-xs text-fg-subtle">
                <BigCount value={rangeSize(range)} />
              </span>
              {range.description ? (
                <span className="min-w-0 flex-1 truncate text-sm text-fg-muted">
                  {range.description}
                </span>
              ) : null}
              {canWrite ? (
                <IconButton
                  size="sm"
                  variant="ghost"
                  aria-label={t('ranges.remove', { first: range.first })}
                  onClick={() => setToRemove(range)}
                >
                  <Trash2 aria-hidden />
                </IconButton>
              ) : null}
            </li>
          ))}
        </ul>
      ) : (
        <p className="text-sm text-fg-muted">{t('ranges.empty')}</p>
      )}
      {canWrite ? <AddRangeForm subnet={subnet} /> : null}
      <RemoveRangeDialog subnet={subnet} range={toRemove} onClose={() => setToRemove(null)} />
    </section>
  )
}

/** Number of addresses of a range, from its text bounds (IPv6 safe). */
function rangeSize(range: SubnetRange): bigint {
  try {
    const first = BigInt(`0x${toHex(range.first)}`)
    const last = BigInt(`0x${toHex(range.last)}`)
    return last >= first ? last - first + 1n : 0n
  } catch {
    return 0n
  }
}

function toHex(ip: string): string {
  const groups = ip.split('.')
  if (groups.length === 4) {
    return groups.map((g) => Number(g).toString(16).padStart(2, '0')).join('')
  }
  // IPv6: strip the zone, expand :: into the missing zero groups.
  const clean = ip.split('%')[0]
  const [head, tail = ''] = clean.split('::')
  const headGroups = head ? head.split(':') : []
  const tailGroups = tail ? tail.split(':') : []
  const missing = Math.max(8 - headGroups.length - tailGroups.length, 0)
  const zeros: string[] = Array.from({ length: missing }, () => '0')
  return [...headGroups, ...zeros, ...tailGroups].map((g) => g.padStart(4, '0')).join('')
}

function AddRangeForm({ subnet }: { subnet: Subnet }) {
  const { t } = useTranslation('ipam')
  const formId = useId()
  const create = useCreateSubnetRange(subnet.id)
  const form = useZodForm(rangeSchema, {
    defaultValues: { first: '', last: '', description: '' },
  })

  const submit = async (values: RangeFormInput) => {
    try {
      await create.mutateAsync(toCreateRangeRequest(values))
      notify.success(t('ranges.created', { first: values.first, last: values.last }))
      form.reset()
    } catch (error) {
      applyApiErrorToForm(error, form)
    }
  }

  return (
    <Form
      id={formId}
      form={form}
      onSubmit={submit}
      className="gap-4 border-t border-line-subtle pt-4"
    >
      <FormError />
      <div className="grid gap-4 sm:grid-cols-[minmax(0,1fr)_minmax(0,1fr)_minmax(0,1.4fr)_auto] sm:items-end">
        <FormTextField
          name="first"
          label={t('ranges.first')}
          mono
          required
          autoComplete="off"
          spellCheck={false}
        />
        <FormTextField
          name="last"
          label={t('ranges.last')}
          mono
          required
          autoComplete="off"
          spellCheck={false}
        />
        <FormTextField name="description" label={t('ranges.descriptionLabel')} />
        <Button
          type="submit"
          form={formId}
          icon={<Plus aria-hidden />}
          loading={create.isPending}
          className="sm:mb-px"
        >
          {t('ranges.add')}
        </Button>
      </div>
    </Form>
  )
}

function RemoveRangeDialog({
  subnet,
  range,
  onClose,
}: {
  subnet: Subnet
  range: SubnetRange | null
  onClose: () => void
}) {
  const { t } = useTranslation('ipam')
  const remove = useDeleteSubnetRange(subnet.id)
  if (!range) return null
  return (
    <ConfirmDialog
      open
      onOpenChange={(open) => {
        if (!open) onClose()
      }}
      title={t('ranges.removeTitle', { first: range.first, last: range.last })}
      description={t('ranges.removeDescription')}
      confirmLabel={t('ranges.removeConfirm')}
      onConfirm={async () => {
        try {
          await remove.mutateAsync(range.id)
          notify.success(t('ranges.removed'))
          onClose()
        } catch (error) {
          notify.error(error, t('ranges.removeFailed'))
        }
      }}
    />
  )
}
