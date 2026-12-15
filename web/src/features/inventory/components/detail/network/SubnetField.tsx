import { useMemo, useState } from 'react'
import { useController } from 'react-hook-form'
import { useTranslation } from 'react-i18next'

import { fieldErrorMessage } from '@/components/forms/fieldError'
import { Combobox, type ComboboxOption } from '@/components/ui/Combobox'
import { Field } from '@/components/ui/Field'
import { formatPercent } from '@/lib/format'
import { useDebounce } from '@/lib/hooks/useDebounce'

import type { AllocateInput } from '../../../lib/allocateSchema'
import { useSubnetOptions } from '../../../relatedApi'

/** Searchable subnet picker showing the free addresses left in each subnet. */
export function SubnetField() {
  const { t } = useTranslation('inventory')
  const [search, setSearch] = useState('')
  const q = useDebounce(search, 250)
  const subnets = useSubnetOptions(q, { enabled: true })
  const { field, fieldState } = useController<AllocateInput, 'subnet_id'>({ name: 'subnet_id' })
  const options = useMemo<ComboboxOption[]>(
    () =>
      (subnets.data?.items ?? []).map((s) => ({
        value: s.id,
        label: s.name ? `${s.cidr} · ${s.name}` : s.cidr,
        description: t('network.subnetUsage', {
          free: s.usage.free,
          used: formatPercent(s.usage.utilization_pct, { decimals: 0 }),
        }),
        disabled: s.usage.free === '0',
      })),
    [subnets.data, t],
  )
  return (
    <Field label={t('network.subnet')} required error={fieldErrorMessage(fieldState.error)}>
      <Combobox
        value={field.value}
        onChange={(v) => field.onChange(v)}
        onBlur={field.onBlur}
        onSearchChange={setSearch}
        options={options}
        loading={subnets.isFetching}
        placeholder={t('network.subnetPlaceholder')}
        searchPlaceholder={t('network.subnetSearch')}
        emptyText={t('network.noSubnets')}
      />
    </Field>
  )
}
