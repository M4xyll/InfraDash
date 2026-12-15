import { useFormContext, useWatch } from 'react-hook-form'
import { useTranslation } from 'react-i18next'

import type { AssetKind } from '@/api/types'
import { FormTextField } from '@/components/forms/FormTextField'

import type { AssetFormInput } from '../../lib/assetSchema'
import { KIND_SUBTYPES } from '../../lib/kinds'

import { FormSection } from './FormSection'
import { KindField } from './KindField'
import { OptionalSelectField } from './OptionalSelectField'
import type { FieldLock } from './fieldLock'

/** Kind (create only), name, hostname and subtype. */
export function IdentitySection({
  kinds,
  lock,
}: {
  /** Kinds offered when creating; empty when editing (kind is immutable). */
  kinds: readonly AssetKind[]
  lock: FieldLock
}) {
  const { t } = useTranslation('inventory')
  const { control } = useFormContext<AssetFormInput>()
  const kind = useWatch({ control, name: 'kind' })
  return (
    <FormSection title={t('form.sections.identity')}>
      {kinds.length > 1 ? <KindField kinds={kinds} /> : null}
      <FormTextField<AssetFormInput>
        name="name"
        label={t('form.name')}
        required
        autoComplete="off"
        placeholder={t(`form.placeholders.name.${kind}`)}
        className="sm:col-span-2"
      />
      <FormTextField<AssetFormInput>
        name="hostname"
        label={t('form.hostname')}
        mono
        autoComplete="off"
        spellCheck={false}
        placeholder={t('form.placeholders.hostname')}
        disabled={lock.locked('hostname')}
        description={lock.hint('hostname')}
      />
      <OptionalSelectField
        name="subtype"
        label={t('form.subtype')}
        noneLabel={t('form.none')}
        options={KIND_SUBTYPES[kind].map((s) => ({ value: s, label: t(`subtypes.${s}`) }))}
        disabled={lock.locked('subtype')}
        description={lock.hint('subtype')}
      />
    </FormSection>
  )
}
