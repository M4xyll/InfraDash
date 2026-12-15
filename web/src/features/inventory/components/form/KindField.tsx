import { useController, useFormContext } from 'react-hook-form'
import { useTranslation } from 'react-i18next'

import type { AssetKind } from '@/api/types'
import { AssetIcon } from '@/components/data/AssetIcon'
import { Field } from '@/components/ui/Field'
import { RadioGroup } from '@/components/ui/RadioGroup'

import type { AssetFormInput } from '../../lib/assetSchema'
import { PARENT_KINDS } from '../../lib/kinds'

/** Static class names (Tailwind cannot see computed ones) per number of kinds. */
const ROW_CLASSES: Record<number, string | undefined> = {
  2: 'sm:grid-cols-2',
  3: 'sm:grid-cols-3',
}

/**
 * Kind choice of a new asset. Switching kind clears what no longer applies
 * (subtype, a parent of the wrong kind) so the form never holds a value the
 * server would reject.
 */
export function KindField({ kinds }: { kinds: readonly AssetKind[] }) {
  const { t } = useTranslation('inventory')
  const { control, getValues, setValue } = useFormContext<AssetFormInput>()
  const { field } = useController({ control, name: 'kind' })
  return (
    <Field label={t('form.kind')} className="sm:col-span-2">
      <RadioGroup<AssetKind>
        value={field.value}
        onValueChange={(kind) => {
          field.onChange(kind)
          setValue('subtype', '')
          const parentKind = getValues('parent_kind')
          const keep = parentKind !== null && PARENT_KINDS[kind].includes(parentKind)
          if (!keep) {
            setValue('parent_id', null)
            setValue('parent_kind', null)
          }
        }}
        variant="cards"
        // Stacked on phones (three tiles do not fit side by side), a row from sm up.
        orientation="vertical"
        className={ROW_CLASSES[kinds.length]}
        options={kinds.map((k) => ({
          value: k,
          label: t(`common:assetKind.${k}`),
          icon: <AssetIcon kind={k} />,
        }))}
      />
    </Field>
  )
}
