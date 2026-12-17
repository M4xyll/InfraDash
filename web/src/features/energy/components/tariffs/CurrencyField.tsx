import { useId } from 'react'
import { useController, useFormContext } from 'react-hook-form'
import { useTranslation } from 'react-i18next'

import { fieldErrorMessage } from '@/components/forms/fieldError'
import { Field } from '@/components/ui/Field'
import { Input } from '@/components/ui/Input'

import type { TariffFormValues } from '../../lib/tariffForm'

/**
 * ISO 4217 code with suggestions (a native datalist: any code stays
 * possible, as the server accepts every three-letter code).
 */
export function CurrencyField({
  name,
  suggestions,
}: {
  name: 'currency'
  suggestions: readonly string[]
}) {
  const { t } = useTranslation('energy')
  const listId = useId()
  const { control } = useFormContext<TariffFormValues>()
  const { field, fieldState } = useController({ control, name })
  const { ref, ...bind } = field
  return (
    <Field
      label={t('tariffForm.currency')}
      description={t('tariffForm.currencyHint')}
      error={fieldErrorMessage(fieldState.error)}
      required
    >
      <Input
        ref={ref}
        name={bind.name}
        value={bind.value}
        onChange={(e) => bind.onChange(e.target.value.toUpperCase())}
        onBlur={bind.onBlur}
        list={listId}
        maxLength={3}
        autoComplete="off"
        spellCheck={false}
        placeholder="EUR"
        mono
        className="uppercase"
      />
      <datalist id={listId}>
        {suggestions.map((c) => (
          <option key={c} value={c} />
        ))}
      </datalist>
    </Field>
  )
}
