import { ArrowRight, PlugZap, Plus, X } from 'lucide-react'
import type { ReactNode } from 'react'
import { get, useFieldArray, useFormContext, useFormState } from 'react-hook-form'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'

import type { EnergyPDU } from '@/api/types'
import { fieldErrorMessage } from '@/components/forms/fieldError'
import { FormNumberField, FormSelectField } from '@/components/forms'
import { Button } from '@/components/ui/Button'
import { IconButton } from '@/components/ui/IconButton'
import { Skeleton } from '@/components/ui/Skeleton'

import { SOURCE_LIMITS, type SourceFormValues } from '../../lib/sourceForm'

/** Visible column labels on the first row; later rows keep a screen-reader label only. */
function label(visible: string, hidden: string, index: number): ReactNode {
  return index === 0 ? visible : <span className="sr-only">{hidden}</span>
}

/**
 * Outlets feeding the server (one per power supply, up to 8). An outlet
 * belongs to one server at a time: the server answers 409 otherwise, shown
 * as the form error.
 */
export function PduOutletsField({ pdus }: { pdus: readonly EnergyPDU[] | undefined }) {
  const { t } = useTranslation('energy')
  const { control } = useFormContext<SourceFormValues>()
  const { fields, append, remove } = useFieldArray({ control, name: 'outlets' })
  const { errors } = useFormState({ control, name: 'outlets' })

  if (!pdus) return <Skeleton className="h-16 w-full rounded-md" />
  if (pdus.length === 0) {
    return (
      <div className="flex flex-col items-start gap-2 rounded-md border border-line-subtle bg-surface-2/50 px-3 py-3 text-sm">
        <span className="flex items-center gap-2 font-medium text-fg">
          <PlugZap className="size-4 text-fg-subtle" aria-hidden />
          {t('sourceForm.noPdus')}
        </span>
        <span className="text-xs text-fg-subtle">{t('sourceForm.noPdusHint')}</span>
        <Link
          to="/energy/pdus"
          className="inline-flex items-center gap-1 rounded-xs text-sm font-medium text-accent-ink underline-offset-2 hover:underline"
        >
          {t('sourceForm.managePdus')}
          <ArrowRight className="size-3.5" aria-hidden />
        </Link>
      </div>
    )
  }

  const options = pdus.map((p) => ({
    value: p.id,
    label: p.name,
    textValue: p.name,
    description: p.location ? `${p.host} · ${p.location.name}` : p.host,
  }))
  // Array-level error ("1 to 8 outlets"), from zod (`root`) or a 422 on `outlets`.
  const arrayError = errors.outlets as
    { message?: string; type?: string; root?: { message?: string; type?: string } } | undefined
  const arrayMessage = arrayError?.message ?? arrayError?.root?.message
  const listError = arrayMessage
    ? fieldErrorMessage({ type: 'server', message: arrayMessage })
    : undefined

  return (
    <div className="flex flex-col gap-3">
      <ul className="flex flex-col gap-3">
        {fields.map((field, index) => {
          const rowError: { message?: string; type?: string } | undefined = get(
            errors,
            `outlets.${index}`,
          )
          const rowMessage =
            rowError && typeof rowError.message === 'string'
              ? fieldErrorMessage({ type: rowError.type ?? 'server', message: rowError.message })
              : undefined
          return (
            <li key={field.id} className="flex flex-col gap-1">
              <div className="grid grid-cols-[minmax(0,1fr)_7rem_auto] items-start gap-2">
                <FormSelectField<SourceFormValues>
                  name={`outlets.${index}.pdu_id`}
                  label={label(t('sourceForm.pdu'), t('sourceForm.pduN', { n: index + 1 }), index)}
                  placeholder={t('sourceForm.pickPdu')}
                  options={options}
                />
                <FormNumberField<SourceFormValues>
                  name={`outlets.${index}.outlet`}
                  label={label(
                    t('sourceForm.outlet'),
                    t('sourceForm.outletN', { n: index + 1 }),
                    index,
                  )}
                  min={1}
                  max={SOURCE_LIMITS.maxOutlet}
                />
                <IconButton
                  icon={<X />}
                  label={t('sourceForm.removeOutlet', { n: index + 1 })}
                  disabled={fields.length <= 1}
                  onClick={() => remove(index)}
                  className={index === 0 ? 'mt-6' : 'mt-1.5'}
                />
              </div>
              {rowMessage ? (
                <p role="alert" className="text-xs font-medium text-down">
                  {rowMessage}
                </p>
              ) : null}
            </li>
          )
        })}
      </ul>
      {listError ? (
        <p role="alert" className="text-xs font-medium text-down">
          {listError}
        </p>
      ) : null}
      <div className="flex flex-wrap items-center gap-3">
        <Button
          size="sm"
          icon={<Plus />}
          disabled={fields.length >= SOURCE_LIMITS.maxOutlets}
          onClick={() => append({ pdu_id: pdus[0]?.id ?? '', outlet: null })}
        >
          {t('sourceForm.addOutlet')}
        </Button>
        <span className="text-xs text-fg-subtle">{t('sourceForm.outletsHint')}</span>
      </div>
    </div>
  )
}
