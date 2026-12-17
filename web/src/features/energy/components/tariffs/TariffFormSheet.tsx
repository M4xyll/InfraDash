import { History, ReceiptText } from 'lucide-react'
import { useId, useMemo } from 'react'
import { useWatch } from 'react-hook-form'
import { useTranslation } from 'react-i18next'

import { hasStatus } from '@/api/errors'
import type { EnergyTariff } from '@/api/types'
import {
  Form,
  FormError,
  FormLocationPickerField,
  FormNumberField,
  FormRadioGroupField,
  FormTextareaField,
  FormTextField,
  useZodForm,
} from '@/components/forms'
import { Button } from '@/components/ui/Button'
import { Sheet, SheetContent } from '@/components/ui/Sheet'
import { notify } from '@/components/ui/toast'
import { cn } from '@/lib/cn'

import { useCreateTariff, useUpdateTariff } from '../../api'
import { useOpenSession } from '../../hooks/useOpenSession'
import { normalizeCurrency } from '../../lib/money'
import {
  buildTariffSchema,
  TARIFF_LIMITS,
  tariffDefaults,
  toCreateTariffRequest,
  toUpdateTariffRequest,
  type TariffFormValues,
  type TariffPreset,
} from '../../lib/tariffForm'
import { CurrencyField } from './CurrencyField'

export interface TariffFormSheetProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  /** Tariff to edit; null to create one from `preset`. */
  tariff: EnergyTariff | null
  preset: TariffPreset
  /** Currencies to suggest (in use first). */
  currencies: readonly string[]
}

/** Create a price (default tariff or a location's) or edit one. */
export function TariffFormSheet({ open, onOpenChange, ...props }: TariffFormSheetProps) {
  const session = useOpenSession(open)
  return (
    <Sheet open={open} onOpenChange={onOpenChange}>
      <TariffFormContent key={session} {...props} onDone={() => onOpenChange(false)} />
    </Sheet>
  )
}

function TariffFormContent({
  tariff,
  preset,
  currencies,
  onDone,
}: Omit<TariffFormSheetProps, 'open' | 'onOpenChange'> & { onDone: () => void }) {
  const { t } = useTranslation('energy')
  const formId = useId()
  const create = useCreateTariff()
  const update = useUpdateTariff()
  const editing = tariff !== null
  const schema = useMemo(() => buildTariffSchema(editing), [editing])
  const form = useZodForm(schema, { defaultValues: tariffDefaults(tariff, preset) })
  const [scope, currency, from] = useWatch({
    control: form.control,
    name: ['scope', 'currency', 'effective_from'],
  })
  const pending = create.isPending || update.isPending
  const backdated = from !== '' && from < preset.today
  const code = normalizeCurrency(currency)

  const submit = async (values: TariffFormValues) => {
    try {
      if (tariff) {
        await update.mutateAsync({ id: tariff.id, body: toUpdateTariffRequest(values) })
        notify.success(t('tariffForm.updated'))
      } else {
        await create.mutateAsync(toCreateTariffRequest(values))
        notify.success(t('tariffForm.created'))
      }
      onDone()
    } catch (error) {
      // One price per scope and start date.
      if (hasStatus(error, 409)) {
        form.setError(
          'effective_from',
          { type: 'server', message: 'energy:tariffForm.dateTaken' },
          { shouldFocus: true },
        )
        return
      }
      throw error
    }
  }

  const scopeName = tariff ? (tariff.location?.name ?? t('tariffs.default.title')) : undefined

  return (
    <SheetContent
      icon={<ReceiptText />}
      title={editing ? t('tariffForm.editTitle') : t('tariffForm.createTitle')}
      description={scopeName ?? t('tariffForm.createDescription')}
      footer={
        <>
          <Button variant="ghost" onClick={onDone} disabled={pending}>
            {t('common:actions.cancel')}
          </Button>
          <Button type="submit" form={formId} variant="primary" loading={pending}>
            {editing ? t('common:actions.save') : t('tariffForm.submitCreate')}
          </Button>
        </>
      }
    >
      <Form id={formId} form={form} onSubmit={submit}>
        <FormError />
        {editing ? null : (
          <>
            <FormRadioGroupField<TariffFormValues>
              name="scope"
              label={t('tariffForm.scope')}
              options={[
                {
                  value: 'default',
                  label: t('tariffs.default.title'),
                  description: t('tariffs.default.description'),
                },
                {
                  value: 'location',
                  label: t('tariffForm.scopeLocation'),
                  description: t('tariffForm.scopeLocationHint'),
                },
              ]}
            />
            {scope === 'location' ? (
              <FormLocationPickerField<TariffFormValues>
                name="location_id"
                label={t('tariffForm.location')}
                required
                selected={preset.location ?? null}
              />
            ) : null}
          </>
        )}
        <div className="grid gap-4 sm:grid-cols-[8rem_minmax(0,1fr)]">
          <CurrencyField name="currency" suggestions={currencies} />
          <FormNumberField<TariffFormValues>
            name="price_per_kwh"
            label={t('tariffForm.price')}
            description={t('tariffForm.priceHint')}
            required
            decimal
            min={0}
            max={TARIFF_LIMITS.maxPrice}
            suffix={code ? `${code}/kWh` : 'kWh'}
          />
        </div>
        <FormTextField<TariffFormValues>
          name="effective_from"
          label={t('tariffForm.effectiveFrom')}
          description={t('tariffForm.effectiveFromHint')}
          required
          type="date"
          min={TARIFF_LIMITS.minDate}
          className="sm:max-w-[calc(50%-0.5rem)]"
        />
        <p
          className={cn(
            'flex items-start gap-2 rounded-md border px-3 py-2 text-xs',
            backdated
              ? 'border-degraded/40 bg-degraded-soft text-fg-muted'
              : 'border-line-subtle bg-surface-2/50 text-fg-subtle',
          )}
        >
          <History
            aria-hidden
            className={cn('mt-px size-3.5 shrink-0', backdated && 'text-degraded')}
          />
          {backdated ? t('tariffForm.backdated') : t('tariffForm.repricing')}
        </p>
        <FormTextareaField<TariffFormValues> name="notes" label={t('tariffForm.notes')} rows={3} />
      </Form>
    </SheetContent>
  )
}
